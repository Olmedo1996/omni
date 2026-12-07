package domain

import (
	"crypto/sha256"
	"encoding/base64"

	"github.com/google/uuid"
)

// tokenSecretLen is the number of random bytes of an invitation token.
const tokenSecretLen = 32

// InvitationToken is the token of an invitation link: base64url(tenant id ‖ 32 random
// bytes), spec 0004 §5. The company id inside only says where to look for the hash; the
// random part is what grants access. The database stores only TokenHash.
type InvitationToken struct {
	TenantID uuid.UUID
	Value    string
}

// NewInvitationToken builds the token of tenantID with secret (32 random bytes).
func NewInvitationToken(tenantID uuid.UUID, secret []byte) (InvitationToken, error) {
	if len(secret) != tokenSecretLen {
		return InvitationToken{}, ErrInvalidToken
	}
	raw := make([]byte, 0, 16+tokenSecretLen)
	raw = append(raw, tenantID[:]...)
	raw = append(raw, secret...)
	return InvitationToken{TenantID: tenantID, Value: base64.RawURLEncoding.EncodeToString(raw)}, nil
}

// ParseInvitationToken reads the company of a token. Any malformed token (length,
// alphabet, padding, nil company) returns ErrInvalidToken.
func ParseInvitationToken(s string) (InvitationToken, error) {
	if len(s) != base64.RawURLEncoding.EncodedLen(16+tokenSecretLen) {
		return InvitationToken{}, ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(s)
	if err != nil || len(raw) != 16+tokenSecretLen {
		return InvitationToken{}, ErrInvalidToken
	}
	tid, err := uuid.FromBytes(raw[:16])
	if err != nil || tid == uuid.Nil {
		return InvitationToken{}, ErrInvalidToken
	}
	return InvitationToken{TenantID: tid, Value: s}, nil
}

// Hash is the SHA-256 of the whole token, the only form stored.
func (t InvitationToken) Hash() []byte {
	h := sha256.Sum256([]byte(t.Value))
	return h[:]
}
