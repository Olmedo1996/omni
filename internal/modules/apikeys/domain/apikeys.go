// Package domain holds the rules of company API keys (spec 0043): the format of a key, its
// limits and when it works. Pure: no I/O.
package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Prefix starts every key, so that a key pasted somewhere it should not be is easy to find.
const Prefix = "omni_"

// Limits of spec 0043 §5.
const (
	MaxActive  = 20
	MaxNameLen = 80
	// RevokedShownFor is how long a revoked key stays in the list.
	RevokedShownFor = 30 * 24 * time.Hour
)

// ExpiryChoices are the lifetimes an administrator picks from, in days; 0 never expires.
var ExpiryChoices = map[int]bool{0: true, 30: true, 90: true, 365: true}

// Errors.
var (
	ErrNotFound     = errors.New("apikeys: not found")
	ErrForbidden    = errors.New("apikeys: forbidden")
	ErrNameTaken    = errors.New("apikeys: name taken")
	ErrLimitReached = errors.New("apikeys: limit reached")
	// ErrInvalidKey: unknown, malformed, revoked or expired; the caller never learns which.
	ErrInvalidKey = errors.New("apikeys: invalid key")
)

// FieldError is a problem with one field of a request.
type FieldError struct{ Field, Code string }

// ValidationError lists the problems of a request (422).
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "apikeys: validation failed" }

// State of a key as the list shows it.
type State string

// States.
const (
	StateActive  State = "active"
	StateExpired State = "expired"
	StateRevoked State = "revoked"
)

// Key is a company API key, without its secret.
type Key struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	UserID     uuid.UUID
	Name       string
	Hint       string
	ReadOnly   bool
	ExpiresAt  *time.Time
	CreatedBy  *uuid.UUID
	CreatedAt  time.Time
	LastUsedAt *time.Time
	RevokedAt  *time.Time
}

// StateAt is the state of k at now.
func (k Key) StateAt(now time.Time) State {
	switch {
	case k.RevokedAt != nil:
		return StateRevoked
	case k.ExpiresAt != nil && !now.Before(*k.ExpiresAt):
		return StateExpired
	}
	return StateActive
}

// NewKey is what an administrator asks for.
type NewKey struct {
	Name          string
	ReadOnly      bool
	ExpiresInDays int
}

// Normalize trims the name and checks the request.
func (n NewKey) Normalize() (NewKey, error) {
	n.Name = strings.Join(strings.Fields(n.Name), " ")
	var fields []FieldError
	switch l := utf8.RuneCountInString(n.Name); {
	case l == 0:
		fields = append(fields, FieldError{"name", "required"})
	case l > MaxNameLen:
		fields = append(fields, FieldError{"name", "too_long"})
	}
	if !ExpiryChoices[n.ExpiresInDays] {
		fields = append(fields, FieldError{"expires_in_days", "invalid"})
	}
	if len(fields) > 0 {
		return n, &ValidationError{Fields: fields}
	}
	return n, nil
}

// ExpiresAt is when a key made at now with this request stops working; nil for never.
func (n NewKey) ExpiresAt(now time.Time) *time.Time {
	if n.ExpiresInDays == 0 {
		return nil
	}
	t := now.Add(time.Duration(n.ExpiresInDays) * 24 * time.Hour)
	return &t
}

// Secret is a key as it is shown once: Prefix and base64url(company 16 bytes + 32 random bytes).
type Secret string

// NewSecret makes the secret of a key of tenant, reading 32 bytes from random.
func NewSecret(tenant uuid.UUID, random io.Reader) (Secret, error) {
	buf := make([]byte, 48)
	copy(buf, tenant[:])
	if _, err := io.ReadFull(random, buf[16:]); err != nil {
		return "", err
	}
	return Secret(Prefix + base64.RawURLEncoding.EncodeToString(buf)), nil
}

// Hash is what the database keeps of a secret.
func (s Secret) Hash() []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

// Hint is the last four characters, to recognise the key in a list.
func (s Secret) Hint() string { return string(s[len(s)-4:]) }

// ParseSecret reads the company of a key; ErrInvalidKey when it is not one of ours.
func ParseSecret(raw string) (Secret, uuid.UUID, error) {
	body, ok := strings.CutPrefix(raw, Prefix)
	if !ok || len(body) != 64 {
		return "", uuid.Nil, ErrInvalidKey
	}
	buf, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || len(buf) != 48 {
		return "", uuid.Nil, ErrInvalidKey
	}
	t, err := uuid.FromBytes(buf[:16])
	if err != nil || t == uuid.Nil {
		return "", uuid.Nil, ErrInvalidKey
	}
	return Secret(raw), t, nil
}

// FromHeader returns the key of an Authorization header, or "" when the header is not a
// Bearer one with our Prefix.
func FromHeader(authorization string) string {
	scheme, cred, ok := strings.Cut(strings.TrimSpace(authorization), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	cred = strings.TrimSpace(cred)
	if !strings.HasPrefix(cred, Prefix) {
		return ""
	}
	return cred
}
