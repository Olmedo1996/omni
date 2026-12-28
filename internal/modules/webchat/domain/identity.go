package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxIdentifier is the longest identifier a site may give for a user.
const MaxIdentifier = 255

// ValidIdentifier reports whether a site's user identifier can be stored: 1 to 255
// characters, no control characters.
func ValidIdentifier(id string) bool {
	n := utf8.RuneCountInString(id)
	return n >= 1 && n <= MaxIdentifier && utf8.ValidString(id) && !strings.ContainsFunc(id, isControl)
}

// Sign is the HMAC-SHA256 of the identifier with the secret, in lower-case hex: what the
// site computes in its server (same scheme as Chatwoot's identifier_hash).
func Sign(secret, identifier string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(identifier))
	return hex.EncodeToString(m.Sum(nil))
}

// Secrets are the identity secrets of a widget: the current one and, for 24 hours after a
// rotation, the previous one.
type Secrets struct {
	Current       string
	Previous      string
	PreviousUntil time.Time
}

// ClaimsMessage is what a site signs to vouch for the email and phone of its user too
// (spec 0065 §7): the identifier, the email and the phone, one per line.
func ClaimsMessage(identifier, email, phone string) string {
	return identifier + "\n" + email + "\n" + phone
}

// VerifyClaims reports whether hash signs the identifier, email and phone together, as
// Verify does for the identifier alone.
func (s Secrets) VerifyClaims(identifier, email, phone, hash string, now time.Time) bool {
	if !ValidIdentifier(identifier) {
		return false
	}
	return s.verify(ClaimsMessage(identifier, email, phone), hash, now)
}

// Verify reports whether hash signs identifier with the current secret, or with the
// previous one while its grace lasts. The comparison takes constant time.
func (s Secrets) Verify(identifier, hash string, now time.Time) bool {
	if !ValidIdentifier(identifier) {
		return false
	}
	return s.verify(identifier, hash, now)
}

func (s Secrets) verify(message, hash string, now time.Time) bool {
	got, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(hash)))
	if err != nil || len(got) != sha256.Size {
		return false
	}
	candidates := []string{s.Current}
	if s.Previous != "" && now.Before(s.PreviousUntil) {
		candidates = append(candidates, s.Previous)
	}
	ok := false
	for _, secret := range candidates {
		if secret == "" {
			continue
		}
		want, _ := hex.DecodeString(Sign(secret, message))
		if hmac.Equal(got, want) {
			ok = true
		}
	}
	return ok
}

// Credential keys of a widget connection (stored encrypted by integrations).
const (
	CredSecret         = "hmac_secret"
	CredPrevious       = "hmac_secret_previous" //nolint:gosec // a credential key name, not a credential
	CredPreviousUntil  = "hmac_previous_until"  //nolint:gosec // a credential key name, not a credential
	SecretGrace        = 24 * time.Hour
	secretRandomLength = 32
)

// NewSecret makes an identity secret: 32 random bytes in lower-case hex.
func NewSecret(r interface{ Read([]byte) (int, error) }) (string, error) {
	b := make([]byte, secretRandomLength)
	if _, err := readFull(r, b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ValidSecret reports whether s looks like a secret NewSecret made.
func ValidSecret(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == secretRandomLength && strings.ToLower(s) == s
}

// SecretsFrom reads the identity secrets of stored credentials. A previous secret without
// a valid end of grace is ignored.
func SecretsFrom(creds map[string]string) Secrets {
	s := Secrets{Current: creds[CredSecret]}
	if until, err := time.Parse(time.RFC3339, creds[CredPreviousUntil]); err == nil && creds[CredPrevious] != "" {
		s.Previous, s.PreviousUntil = creds[CredPrevious], until
	}
	return s
}

// Rotated are the credentials after a rotation: a new secret, the old one valid for
// SecretGrace more.
func Rotated(current, next string, now time.Time) map[string]string {
	return map[string]string{
		CredSecret: next, CredPrevious: current, CredPreviousUntil: now.Add(SecretGrace).UTC().Format(time.RFC3339),
	}
}
