package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Passkeys (spec 0046): a credential of the browser or the phone that opens a session by
// itself (it is something the person has, unlocked with something they know or are).
const (
	// WebAuthnChallengeTTL is how long a ceremony started by the server waits for the browser.
	WebAuthnChallengeTTL = 5 * time.Minute
	// MaxPasskeyNameLen bounds the name the person gives a passkey.
	MaxPasskeyNameLen = 60
	// DefaultPasskeyName is the name of a new passkey until the person renames it.
	DefaultPasskeyName = "Passkey"
)

// WebAuthnPurpose is what a WebAuthn ceremony is for (webauthn_challenges.purpose).
type WebAuthnPurpose string

const (
	// PurposeRegister adds a passkey to a signed-in person.
	PurposeRegister WebAuthnPurpose = "register"
	// PurposeLogin opens a session without a known person (discoverable passkey).
	PurposeLogin WebAuthnPurpose = "login"
	// PurposeSecondStep finishes a login after the password.
	PurposeSecondStep WebAuthnPurpose = "second_step"
)

// Errors of the passkey use cases.
var (
	// ErrPasskeyInvalid: the browser's answer does not verify (signature, origin, challenge,
	// unknown or someone else's credential), or the ceremony expired or was used.
	ErrPasskeyInvalid = errors.New("identity: passkey invalid")
	// ErrUserVerificationRequired: the authenticator did not check the person (PIN,
	// fingerprint, face), so the passkey does not count as two steps.
	ErrUserVerificationRequired = errors.New("identity: passkey without user verification")
	// ErrPasskeyCloned: the signature counter went back, the passkey may have been copied.
	ErrPasskeyCloned = errors.New("identity: passkey counter went back")
	// ErrPasskeyNotFound: no passkey of the person has that id.
	ErrPasskeyNotFound = errors.New("identity: passkey not found")
	// ErrLastFactor: a company of the person requires two steps and this passkey is their
	// only way to give them (no app and no other passkey).
	ErrLastFactor = errors.New("identity: last second factor")
	// ErrPasskeysUnavailable: the process has no dashboard address to bind passkeys to.
	ErrPasskeysUnavailable = errors.New("identity: passkeys unavailable")
)

// Passkey is a stored credential of a person, as the profile lists it.
type Passkey struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Name           string
	CreatedAt      time.Time
	LastUsedAt     *time.Time
	BackupEligible bool
	BackupState    bool
}

// SignCountOK reports whether newCount may follow stored (spec 0046 §5): a counter that
// was ever above 0 must grow; authenticators that never count (synced passkeys) send 0.
func SignCountOK(stored, newCount uint32) bool {
	if stored == 0 && newCount == 0 {
		return true
	}
	return newCount > stored
}

// PasskeyName trims name and checks its length; empty gives DefaultPasskeyName.
func PasskeyName(name string) (string, error) {
	n := strings.TrimSpace(name)
	switch {
	case n == "":
		return DefaultPasskeyName, nil
	case utf8.RuneCountInString(n) > MaxPasskeyNameLen:
		return "", FieldErr("name", CodeTooLong)
	}
	return n, nil
}
