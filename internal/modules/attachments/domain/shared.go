package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"strings"
	"time"

	"github.com/google/uuid"
)

// A shared link (spec 0074) lets a provider that takes files only by a public address, like
// Instagram, download one file of a message without a session. Nothing is stored: the token
// carries the company, the file and when it stops working, signed with a key of the server.
// It works for a few minutes, the time the provider takes to fetch it while omni sends.

// SharedFor is how long a shared link works; each attempt to send makes a new one.
const SharedFor = 15 * time.Minute

// SharedPath is where the public route of the shared links hangs.
const SharedPath = "/api/public/v1/files/"

// SharedKey derives the key of the shared links from the secret of the server, so the same
// secret never signs two kinds of things.
func SharedKey(secret []byte) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("omni attachments shared link v1"))
	return m.Sum(nil)
}

const sharedPayload = 16 + 16 + 8

var b64 = base64.RawURLEncoding

// SharedToken signs a link to one file of a company that works until expires.
func SharedToken(key []byte, tenant, id uuid.UUID, expires time.Time) string {
	p := make([]byte, sharedPayload)
	copy(p, tenant[:])
	copy(p[16:], id[:])
	binary.BigEndian.PutUint64(p[32:], uint64(expires.Unix())) //nolint:gosec // a date after 1970
	return b64.EncodeToString(p) + "." + b64.EncodeToString(sharedMAC(key, p))
}

// ParseShared checks a token and returns its company and file. ErrNotFound for a token that is
// malformed, signed with another key or expired at now: a caller never learns which.
func ParseShared(key []byte, token string, now time.Time) (tenant, id uuid.UUID, err error) {
	payload, mac, ok := strings.Cut(token, ".")
	if !ok || len(token) > 128 {
		return uuid.Nil, uuid.Nil, ErrNotFound
	}
	p, err1 := b64.DecodeString(payload)
	m, err2 := b64.DecodeString(mac)
	if err1 != nil || err2 != nil || len(p) != sharedPayload || !hmac.Equal(m, sharedMAC(key, p)) {
		return uuid.Nil, uuid.Nil, ErrNotFound
	}
	if exp := int64(binary.BigEndian.Uint64(p[32:])); now.Unix() >= exp { //nolint:gosec // signed by us
		return uuid.Nil, uuid.Nil, ErrNotFound
	}
	copy(tenant[:], p[:16])
	copy(id[:], p[16:32])
	return tenant, id, nil
}

func sharedMAC(key, payload []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(payload)
	return m.Sum(nil)
}
