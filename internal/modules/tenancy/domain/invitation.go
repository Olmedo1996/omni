package domain

import (
	"net/mail"
	"strings"
	"time"
)

// InvitationTTL is how long an invitation lasts after the last send was requested
// (invite or resend).
const InvitationTTL = 7 * 24 * time.Hour

// MaxEmailLen is the maximum length of an email address.
const MaxEmailLen = 254

// InvitationStatus is the state of an invitation (spec 0004 §5).
type InvitationStatus string

// Invitation states. Only pending and expired ones are open (listed, resent, revoked).
const (
	InvitationPending  InvitationStatus = "pending"
	InvitationExpired  InvitationStatus = "expired"
	InvitationAccepted InvitationStatus = "accepted"
	InvitationRevoked  InvitationStatus = "revoked"
)

// InvitationStatusAt returns the state at now.
func InvitationStatusAt(acceptedAt, revokedAt *time.Time, expiresAt, now time.Time) InvitationStatus {
	switch {
	case acceptedAt != nil:
		return InvitationAccepted
	case revokedAt != nil:
		return InvitationRevoked
	case !now.Before(expiresAt):
		return InvitationExpired
	}
	return InvitationPending
}

// NormalizeEmail trims and lower-cases an invited email and checks its format (the same
// rules as identity's sign-up).
func NormalizeEmail(raw string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(raw))
	if e == "" {
		return "", FieldErr("email", CodeRequired)
	}
	if len(e) > MaxEmailLen {
		return "", FieldErr("email", CodeTooLong)
	}
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || !strings.Contains(e[strings.LastIndexByte(e, '@')+1:], ".") {
		return "", FieldErr("email", CodeInvalidEmail)
	}
	return e, nil
}
