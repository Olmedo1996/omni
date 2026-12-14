package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"

	"github.com/google/uuid"
)

// AttemptTTL is how long a login attempt waits for the provider's answer.
const AttemptTTL = 10 * time.Minute

// Purpose of a login attempt.
type Purpose string

// Purposes.
const (
	PurposeLogin Purpose = "login"
	PurposeTest  Purpose = "test"
	PurposeLink  Purpose = "link"
)

// State is the value the browser carries to the provider and back. It starts with the
// company id, so the callback reads the attempt with RLS before knowing anything else
// (the pattern of webhook tokens, spec 0008), then 32 random bytes. Only its hash is
// stored.
type State struct {
	TenantID uuid.UUID
	Value    string
}

// NewState returns a fresh state for tenantID.
func NewState(tenantID uuid.UUID) State {
	b := make([]byte, 16+32)
	copy(b, tenantID[:])
	_, _ = rand.Read(b[16:])
	return State{TenantID: tenantID, Value: base64.RawURLEncoding.EncodeToString(b)}
}

// ParseState reads the company of a state; ok=false when it is not one of ours.
func ParseState(v string) (State, bool) {
	if len(v) > 100 {
		return State{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil || len(b) != 48 {
		return State{}, false
	}
	id, err := uuid.FromBytes(b[:16])
	if err != nil || id == uuid.Nil {
		return State{}, false
	}
	return State{TenantID: id, Value: v}, true
}

// Hash is what the database keeps of a secret value.
func Hash(v string) []byte {
	h := sha256.Sum256([]byte(v))
	return h[:]
}

// RandomString returns n random bytes in base64url (nonce and PKCE verifier).
func RandomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// SafeNext keeps next only when it is a path of the web app: starts with one /, no
// scheme, no backslash, no control characters. Anything else becomes "".
func SafeNext(next string) string {
	if len(next) == 0 || len(next) > 500 || next[0] != '/' {
		return ""
	}
	if len(next) > 1 && (next[1] == '/' || next[1] == '\\') {
		return ""
	}
	for _, c := range next {
		if c < 0x20 || c == 0x7f || c == '\\' {
			return ""
		}
	}
	if len(next) >= 4 && next[:4] == "/api" {
		return ""
	}
	return next
}
