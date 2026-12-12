package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"

	"github.com/google/uuid"
)

// ErrNotFound means the thing asked for does not exist for the caller. For a webhook
// token it also covers every malformed token: the caller learns nothing about why.
var ErrNotFound = errors.New("integrations: not found")

const (
	tenantLen = 16
	secretLen = 32
	// TokenLen is the length of a webhook token: base64url without padding of
	// tenant id (16 bytes) followed by 32 random bytes.
	TokenLen = (tenantLen + secretLen) * 4 / 3 // 64
)

// NewToken builds the webhook token of a connection of tenant. secret must be 32 bytes
// from a cryptographic random source (the caller supplies it, so this stays pure and
// testable). The company id travels inside the token, so the webhook endpoint can open
// a transaction for that company before it has any session (ADR-0037 pattern).
func NewToken(tenant uuid.UUID, secret []byte) (string, error) {
	if tenant == uuid.Nil {
		return "", errors.New("integrations: a webhook token needs a company")
	}
	if len(secret) != secretLen {
		return "", errors.New("integrations: a webhook token needs 32 random bytes")
	}
	raw := make([]byte, 0, tenantLen+secretLen)
	raw = append(raw, tenant[:]...)
	raw = append(raw, secret...)
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// ParseToken checks the shape of token and returns the company inside it and the hash
// to look the connection up with. Anything that is not exactly what NewToken makes is
// ErrNotFound, without repeating the input: it runs before any database work.
func ParseToken(token string) (tenant uuid.UUID, hash []byte, err error) {
	if len(token) != TokenLen {
		return uuid.Nil, nil, ErrNotFound
	}
	raw, decErr := base64.RawURLEncoding.Strict().DecodeString(token)
	if decErr != nil || len(raw) != tenantLen+secretLen {
		return uuid.Nil, nil, ErrNotFound
	}
	copy(tenant[:], raw[:tenantLen])
	if tenant == uuid.Nil {
		return uuid.Nil, nil, ErrNotFound
	}
	return tenant, HashToken(token), nil
}

// HashToken is what the database stores to find a connection by its token: SHA-256.
// The token is random and long, so a plain hash is enough (nothing to brute force).
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
