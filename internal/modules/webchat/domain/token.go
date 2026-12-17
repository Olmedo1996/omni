package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"
)

// Lifetimes of a visitor.
const (
	// VisitorTTL is how long a token lives without use; each session moves it forward.
	VisitorTTL = 180 * 24 * time.Hour
	// tokenRandom is the random part of a token, in bytes.
	tokenRandom = 32
)

// VisitorToken is what a browser holds: the company (16 bytes) and 32 random bytes in
// base64url, 64 characters. Only its SHA-256 is stored, so a copy of the database does not
// give anyone a working token. The company inside lets a request open the right
// transaction before reading anything; it is checked against the stored row.
type VisitorToken struct {
	Tenant uuid.UUID
	Hash   []byte
}

// NewVisitorToken makes a token for the company with r (crypto/rand outside tests).
func NewVisitorToken(r io.Reader, tenant uuid.UUID) (string, VisitorToken, error) {
	b := make([]byte, 16+tokenRandom)
	copy(b, tenant[:])
	if _, err := io.ReadFull(r, b[16:]); err != nil {
		return "", VisitorToken{}, err
	}
	raw := base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(raw))
	return raw, VisitorToken{Tenant: tenant, Hash: h[:]}, nil
}

var errToken = errors.New("webchat: malformed token")

// ParseVisitorToken reads the company and hash of a token without touching the database.
func ParseVisitorToken(raw string) (VisitorToken, error) {
	if len(raw) != 64 {
		return VisitorToken{}, errToken
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(b) != 16+tokenRandom {
		return VisitorToken{}, errToken
	}
	tenant, err := uuid.FromBytes(b[:16])
	if err != nil || tenant == uuid.Nil {
		return VisitorToken{}, errToken
	}
	h := sha256.Sum256([]byte(raw))
	return VisitorToken{Tenant: tenant, Hash: h[:]}, nil
}

// External ids of a visitor as an identity of a contact on the connection.
const (
	anonymousPrefix = "v:"
	verifiedPrefix  = "u:"
)

// AnonymousExternalID is the identity of an anonymous visitor.
func AnonymousExternalID(visitor uuid.UUID) string { return anonymousPrefix + visitor.String() }

// VerifiedExternalID is the identity of a user the site verified with the HMAC.
func VerifiedExternalID(identifier string) string { return verifiedPrefix + identifier }

// ProviderMessageID makes a visitor's message idempotent per (visitor, client message id):
// a retry of the widget gives the same id.
func ProviderMessageID(visitor, clientMessageID uuid.UUID) string {
	return "vis-" + visitor.String() + ":" + clientMessageID.String()
}
