package push

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
	"github.com/Olmedo1996/omni/internal/platform/config"
)

func b64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	require.NoError(t, err)
	return b
}

// TestEncryptRFC8291Vector checks the example of RFC 8291 Appendix A byte for byte.
func TestEncryptRFC8291Vector(t *testing.T) {
	as, err := ecdh.P256().NewPrivateKey(b64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	require.NoError(t, err)
	uaPriv, err := ecdh.P256().NewPrivateKey(b64(t, "q1dXpw3UpT5VOmu_cf_v6ih07Aems3njxI-JWgLcM94"))
	require.NoError(t, err)
	assert.Equal(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
		base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()))
	secret := b64(t, "BTBZMqHH6r4Tts7J_aSIgg")
	salt := b64(t, "DGv6ra1nlYgDCS1FRnbzlw")
	plain := []byte("When I grow up, I want to be a watermelon")

	got, err := encrypt(plain, uaPriv.PublicKey(), as, secret, salt)
	require.NoError(t, err)
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	assert.Equal(t, want, base64.RawURLEncoding.EncodeToString(got))

	back, err := Decrypt(got, uaPriv, secret)
	require.NoError(t, err)
	assert.Equal(t, plain, back)
}

// browser is a fake browser subscribed to a fake push service.
type browser struct {
	key    *ecdh.PrivateKey
	secret []byte
}

func newBrowser(t *testing.T) browser {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(nil)
	require.NoError(t, err)
	return browser{key: k, secret: []byte("0123456789abcdef")}
}

func (b browser) sub(endpoint string) domain.Subscription {
	return domain.Subscription{
		Endpoint: endpoint, P256DH: base64.RawURLEncoding.EncodeToString(b.key.PublicKey().Bytes()),
		Auth: base64.RawURLEncoding.EncodeToString(b.secret),
	}
}

func newSender(t *testing.T, anyHost bool) *Sender {
	t.Helper()
	pub, priv, err := config.GenerateVAPID()
	require.NoError(t, err)
	s, err := New(Config{PublicKey: pub, PrivateKey: priv, Subject: "https://omni.example.com", AnyHost: anyHost})
	require.NoError(t, err)
	return s
}

// verifyVAPID checks the Authorization header the way a push service does.
func verifyVAPID(t *testing.T, header, audience string) {
	t.Helper()
	require.True(t, strings.HasPrefix(header, "vapid t="))
	tok, key, ok := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	require.True(t, ok)
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), b64(t, key))
	require.NoError(t, err)
	parts := strings.Split(tok, ".")
	require.Len(t, parts, 3)
	sig := b64(t, parts[2])
	require.Len(t, sig, 64)
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	assert.True(t, ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])))
	var claims struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}
	require.NoError(t, json.Unmarshal(b64(t, parts[1]), &claims))
	assert.Equal(t, audience, claims.Aud)
	assert.Equal(t, "https://omni.example.com", claims.Sub)
	assert.Greater(t, claims.Exp, time.Now().Unix())
}

func TestSendEncryptsAndSigns(t *testing.T) {
	b := newBrowser(t)
	var got payload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		verifyVAPID(t, r.Header.Get("Authorization"), "http://"+r.Host)
		assert.Equal(t, "aes128gcm", r.Header.Get("Content-Encoding"))
		assert.NotEmpty(t, r.Header.Get("TTL"))
		body, _ := io.ReadAll(r.Body)
		plain, err := Decrypt(body, b.key, b.secret)
		if assert.NoError(t, err) {
			assert.NoError(t, json.Unmarshal(plain, &got))
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	s := newSender(t, true)
	p := app.Push{Title: "#12 Ana", Body: "Te asignaron esta conversación", Tag: "conversation:x", URL: "/c/x"}
	require.NoError(t, s.Send(context.Background(), b.sub(srv.URL+"/push/abc"), p))
	assert.Equal(t, payload(p), got)
}

func TestSendGoneIsExpired(t *testing.T) {
	for _, code := range []int{http.StatusGone, http.StatusNotFound} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
		err := newSender(t, true).Send(context.Background(), newBrowser(t).sub(srv.URL), app.Push{})
		srv.Close()
		assert.ErrorIs(t, err, domain.ErrSubscriptionExpired, code)
	}
}

func TestSendOtherErrorRetries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) }))
	defer srv.Close()
	err := newSender(t, true).Send(context.Background(), newBrowser(t).sub(srv.URL), app.Push{})
	require.Error(t, err)
	assert.NotErrorIs(t, err, domain.ErrSubscriptionExpired)
}

func TestSendRefusesUnknownHost(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer srv.Close()
	err := newSender(t, false).Send(context.Background(), newBrowser(t).sub(srv.URL), app.Push{})
	assert.ErrorIs(t, err, domain.ErrSubscriptionExpired)
	assert.False(t, called)
}

func TestNewRejectsMismatchedKeys(t *testing.T) {
	pub, _, err := config.GenerateVAPID()
	require.NoError(t, err)
	_, priv, err := config.GenerateVAPID()
	require.NoError(t, err)
	_, err = New(Config{PublicKey: pub, PrivateKey: priv})
	assert.Error(t, err)
}
