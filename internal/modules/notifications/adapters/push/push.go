// Package push sends browser pushes (spec 0030 §5.9, ADR-0045): the payload is encrypted
// for the browser with RFC 8291 (aes128gcm, RFC 8188) and the request is signed with a VAPID
// token (RFC 8292). Only the Go standard library is used.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
)

const (
	// recordSize is the record size announced in the header; one record holds the payload.
	recordSize = 4096
	// ttl is how long a push service keeps a push for an offline browser.
	ttl = 24 * time.Hour
	// tokenLife is how long a VAPID token is valid (RFC 8292 allows up to 24 hours).
	tokenLife = 12 * time.Hour
)

// Sender sends pushes signed with one VAPID key pair. It implements app.Pusher.
type Sender struct {
	publicKey string
	key       *ecdsa.PrivateKey
	subject   string
	anyHost   bool
	client    *http.Client
	now       func() time.Time
}

var _ app.Pusher = (*Sender)(nil)

// Config builds a Sender.
type Config struct {
	// PublicKey and PrivateKey are VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY (base64url).
	PublicKey, PrivateKey string
	// Subject is who to contact about the pushes: the https address of the panel.
	Subject string
	// AnyHost accepts endpoints of any host (PUSH_ALLOW_ANY_ENDPOINT).
	AnyHost bool
	// Client defaults to a client with a 10 second timeout that never follows redirects.
	Client *http.Client
}

// New returns a Sender, or an error when the keys are not a P-256 pair.
func New(c Config) (*Sender, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(c.PrivateKey, "="))
	if err != nil {
		return nil, errors.New("push: VAPID private key is not base64url")
	}
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, errors.New("push: VAPID private key is not a P-256 key")
	}
	pub, err := key.PublicKey.Bytes()
	if err != nil {
		return nil, err
	}
	if got := base64.RawURLEncoding.EncodeToString(pub); got != strings.TrimRight(c.PublicKey, "=") {
		return nil, errors.New("push: VAPID public key does not match the private key")
	}
	client := c.Client
	if client == nil {
		client = &http.Client{
			Timeout:       10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &Sender{
		publicKey: base64.RawURLEncoding.EncodeToString(pub), key: key, subject: c.Subject,
		anyHost: c.AnyHost, client: client, now: time.Now,
	}, nil
}

// PublicKey is the key browsers subscribe with (applicationServerKey).
func (s *Sender) PublicKey() string { return s.publicKey }

// payload is what the service worker receives.
type payload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Tag   string `json:"tag"`
	URL   string `json:"url"`
}

// Send encrypts p for the browser and posts it to its push service. A browser that no longer
// takes pushes (404 or 410) is domain.ErrSubscriptionExpired.
func (s *Sender) Send(ctx context.Context, sub domain.Subscription, p app.Push) error {
	if err := domain.ValidateSubscription(sub, s.anyHost); err != nil {
		return domain.ErrSubscriptionExpired // no longer acceptable: forget it
	}
	plain, err := json.Marshal(payload(p))
	if err != nil {
		return err
	}
	body, err := Encrypt(plain, sub.P256DH, sub.Auth)
	if err != nil {
		return domain.ErrSubscriptionExpired
	}
	u, err := url.Parse(sub.Endpoint)
	if err != nil {
		return domain.ErrSubscriptionExpired
	}
	token, err := s.token(u.Scheme + "://" + u.Host)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "vapid t="+token+", k="+s.publicKey)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", fmt.Sprint(int(ttl.Seconds())))
	req.Header.Set("Urgency", "normal")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("push: send: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	_ = resp.Body.Close()
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return domain.ErrSubscriptionExpired
	default:
		return fmt.Errorf("push: push service answered %d", resp.StatusCode)
	}
}

// token is a VAPID JWT (ES256) for the push service at audience.
func (s *Sender) token(audience string) (string, error) {
	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, err := json.Marshal(map[string]any{"aud": audience, "exp": s.now().Add(tokenLife).Unix(), "sub": s.subject})
	if err != nil {
		return "", err
	}
	unsigned := header + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(unsigned))
	r, ss, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	ss.FillBytes(sig[32:])
	return unsigned + "." + enc.EncodeToString(sig), nil
}

// Encrypt encrypts plain for a browser with RFC 8291 (one aes128gcm record). p256dh and auth
// are the browser's keys in base64url.
func Encrypt(plain []byte, p256dh, auth string) ([]byte, error) {
	uaPublic, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(p256dh, "="))
	if err != nil {
		return nil, err
	}
	secret, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(auth, "="))
	if err != nil {
		return nil, err
	}
	if len(plain)+17+16 > recordSize {
		return nil, errors.New("push: payload too large")
	}
	ua, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, err
	}
	as, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return encrypt(plain, ua, as, secret, salt)
}

func encrypt(plain []byte, ua *ecdh.PublicKey, as *ecdh.PrivateKey, secret, salt []byte) ([]byte, error) {
	shared, err := as.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPublic := as.PublicKey().Bytes()
	cek, nonce, err := keys(shared, secret, salt, ua.Bytes(), asPublic)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	record := append(append([]byte{}, plain...), 0x02) // the last (and only) record
	header := make([]byte, 0, 16+4+1+len(asPublic))
	header = append(header, salt...)
	header = binary.BigEndian.AppendUint32(header, recordSize)
	header = append(header, byte(len(asPublic))) //nolint:gosec // a P-256 point: 65 bytes
	header = append(header, asPublic...)
	return gcm.Seal(header, nonce, record, nil), nil
}

// keys derives the content key and nonce of RFC 8291 §3.4 and RFC 8188 §2.2.
func keys(shared, secret, salt, uaPublic, asPublic []byte) (cek, nonce []byte, err error) {
	info := "WebPush: info\x00" + string(uaPublic) + string(asPublic)
	ikm, err := hkdf.Key(sha256.New, shared, secret, info, 32)
	if err != nil {
		return nil, nil, err
	}
	if cek, err = hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16); err != nil {
		return nil, nil, err
	}
	nonce, err = hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	return cek, nonce, err
}

// Decrypt reverses Encrypt with the browser's private key and auth secret (the fake push
// service of the tests and local trials uses it).
func Decrypt(body []byte, ua *ecdh.PrivateKey, secret []byte) ([]byte, error) {
	if len(body) < 21 {
		return nil, errors.New("push: short body")
	}
	salt := body[:16]
	idLen := int(body[20])
	if len(body) < 21+idLen {
		return nil, errors.New("push: short header")
	}
	asPublic := body[21 : 21+idLen]
	as, err := ecdh.P256().NewPublicKey(asPublic)
	if err != nil {
		return nil, err
	}
	shared, err := ua.ECDH(as)
	if err != nil {
		return nil, err
	}
	cek, nonce, err := keys(shared, secret, salt, ua.PublicKey().Bytes(), asPublic)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	record, err := gcm.Open(nil, nonce, body[21+idLen:], nil)
	if err != nil {
		return nil, err
	}
	i := bytes.LastIndexByte(record, 0x02)
	if i < 0 {
		return nil, errors.New("push: no record delimiter")
	}
	return record[:i], nil
}
