package domain

import "time"

// TokenPurpose says what a one-time email link is for.
type TokenPurpose string

// Purposes and lifetimes of the one-time links (spec 0003 §4).
const (
	PurposeEmailVerification TokenPurpose = "email_verification"
	PurposePasswordReset     TokenPurpose = "password_reset"
)

// TTL is how long a link of the purpose is valid.
func (p TokenPurpose) TTL() time.Duration {
	if p == PurposePasswordReset {
		return time.Hour
	}
	return 24 * time.Hour
}

// Retention of expired data (spec 0003 §8), applied by the daily cleanup.
const (
	SessionRetention = 30 * 24 * time.Hour
	TokenRetention   = 7 * 24 * time.Hour
)
