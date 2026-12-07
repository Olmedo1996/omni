package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// tokenLen is the entropy of session and email link tokens: 32 random bytes.
const tokenLen = 32

// NewToken returns a random token (base64url, sent to the user) and its SHA-256 (the
// only thing stored).
func NewToken() (token string, hash []byte, err error) {
	b := make([]byte, tokenLen)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken is the SHA-256 of a token as stored in the database.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
