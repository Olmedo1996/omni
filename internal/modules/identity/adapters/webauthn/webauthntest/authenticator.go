// Package webauthntest is a software passkey for tests (spec 0046): it answers the
// options omni sends like a browser and an authenticator would, with an ES256 key, and can
// misbehave on purpose (no user verification, a counter that goes back, another origin).
package webauthntest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

// Authenticator is one passkey, created by Create.
type Authenticator struct {
	// Origin is the page the answers claim to come from; RPID defaults to its host.
	Origin string
	RPID   string
	// Counting makes every signature count up by one; otherwise the counter stays 0,
	// like a synced passkey.
	Counting bool
	// Count is the counter of the next answer when Counting (it is then incremented).
	Count uint32
	// NoUserVerification answers without the UV flag (a key nobody unlocked).
	NoUserVerification bool
	// Synced sets the backup eligible and backup state flags.
	Synced bool

	key          *ecdsa.PrivateKey
	CredentialID []byte
	UserHandle   []byte
}

// New is a passkey for the dashboard at origin (such as https://app.example.com).
func New(origin string) *Authenticator {
	u, err := url.Parse(origin)
	if err != nil {
		panic(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	id := make([]byte, 32)
	_, _ = rand.Read(id)
	return &Authenticator{Origin: origin, RPID: u.Hostname(), key: key, CredentialID: id}
}

var b64 = base64.RawURLEncoding

const (
	flagUP = 0x01
	flagUV = 0x04
	flagBE = 0x08
	flagBS = 0x10
	flagAT = 0x40
)

func decodeB64(s string) ([]byte, error) {
	if b, err := b64.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

// Create answers creation options (the JSON omni returned under "options") with a new
// credential, as PublicKeyCredential.toJSON() would.
func (a *Authenticator) Create(options []byte) ([]byte, error) {
	var o struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
			User      struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(options, &o); err != nil {
		return nil, err
	}
	handle, err := decodeB64(o.PublicKey.User.ID)
	if err != nil {
		return nil, fmt.Errorf("webauthntest: user id: %w", err)
	}
	a.UserHandle = handle
	clientData := a.clientData("webauthn.create", o.PublicKey.Challenge)

	x, y := a.key.X.FillBytes(make([]byte, 32)), a.key.Y.FillBytes(make([]byte, 32))
	coseKey, err := webauthncbor.Marshal(map[int64]any{1: int64(2), 3: int64(-7), -1: int64(1), -2: x, -3: y})
	if err != nil {
		return nil, err
	}
	attested := make([]byte, 0, 18+len(a.CredentialID)+len(coseKey))
	attested = append(attested, make([]byte, 16)...)                                // AAGUID: none
	attested = binary.BigEndian.AppendUint16(attested, uint16(len(a.CredentialID))) //nolint:gosec // 32 bytes
	attested = append(attested, a.CredentialID...)
	attested = append(attested, coseKey...)
	authData := a.authData(flagAT, attested)

	object, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": authData})
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"id": b64.EncodeToString(a.CredentialID), "rawId": b64.EncodeToString(a.CredentialID), "type": "public-key",
		"authenticatorAttachment": "platform", "clientExtensionResults": map[string]any{},
		"response": map[string]any{
			"clientDataJSON": b64.EncodeToString(clientData), "attestationObject": b64.EncodeToString(object),
			"transports": []string{"internal"},
		},
	})
}

// Get answers request options with a signature of this passkey.
func (a *Authenticator) Get(options []byte) ([]byte, error) {
	var o struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(options, &o); err != nil {
		return nil, err
	}
	clientData := a.clientData("webauthn.get", o.PublicKey.Challenge)
	authData := a.authData(0, nil)
	hash := sha256.Sum256(clientData)
	signed := sha256.Sum256(append(append([]byte{}, authData...), hash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, signed[:])
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"id": b64.EncodeToString(a.CredentialID), "rawId": b64.EncodeToString(a.CredentialID), "type": "public-key",
		"authenticatorAttachment": "platform", "clientExtensionResults": map[string]any{},
		"response": map[string]any{
			"clientDataJSON": b64.EncodeToString(clientData), "authenticatorData": b64.EncodeToString(authData),
			"signature": b64.EncodeToString(sig), "userHandle": b64.EncodeToString(a.UserHandle),
		},
	})
}

func (a *Authenticator) clientData(kind, challenge string) []byte {
	b, _ := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": a.Origin, "crossOrigin": false})
	return b
}

func (a *Authenticator) authData(extra byte, attested []byte) []byte {
	rp := sha256.Sum256([]byte(a.RPID))
	flags := byte(flagUP) | extra
	if !a.NoUserVerification {
		flags |= flagUV
	}
	if a.Synced {
		flags |= flagBE | flagBS
	}
	count := uint32(0)
	if a.Counting {
		count = a.Count
		a.Count++
	}
	out := append([]byte{}, rp[:]...)
	out = append(out, flags)
	out = binary.BigEndian.AppendUint32(out, count)
	return append(out, attested...)
}
