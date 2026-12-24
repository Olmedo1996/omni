package domain

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 TOTP with SHA-1 is what authenticator apps compute.
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Errors of two-step sign-in (spec 0036). The HTTP adapter maps each one to a status and code.
var (
	// ErrInvalidMFACode: the code of the app or the backup code is wrong, or was used.
	ErrInvalidMFACode = errors.New("identity: invalid two-step code")
	// ErrMFAChallengeExpired: the second step of the login is unknown, used, expired, out
	// of tries or of a password that changed: sign in again.
	ErrMFAChallengeExpired = errors.New("identity: two-step challenge expired")
	// ErrMFAAlreadyEnabled: two-step sign-in is already on.
	ErrMFAAlreadyEnabled = errors.New("identity: two-step sign-in already enabled")
	// ErrMFANotPending: there is no setup waiting for its first code.
	ErrMFANotPending = errors.New("identity: no two-step setup pending")
	// ErrMFANotEnabled: two-step sign-in is off.
	ErrMFANotEnabled = errors.New("identity: two-step sign-in not enabled")
	// ErrMFARequiredByTenant: a company of the person requires it, so it cannot be turned off.
	ErrMFARequiredByTenant = errors.New("identity: two-step sign-in required by a company")
	// ErrMFAOtherCompanies: an admin cannot reset someone who belongs to other companies.
	ErrMFAOtherCompanies = errors.New("identity: member belongs to other companies")
)

// Parameters of the codes (spec 0036 §4, §5).
const (
	// TOTPDigits, TOTPStep and TOTPSkew are RFC 6238 as every authenticator app uses it: six
	// digits, 30 second steps, one step of clock drift either way.
	TOTPDigits = 6
	TOTPStep   = 30 * time.Second
	TOTPSkew   = 1
	// TOTPSecretBytes is the size of a secret (160 bits, RFC 4226 recommends at least 128).
	TOTPSecretBytes = 20
	// BackupCodeCount codes of BackupCodeLen characters are given at once.
	BackupCodeCount = 10
	BackupCodeLen   = 10
	// LowBackupCodes and fewer remaining show a warning.
	LowBackupCodes = 3
	// ChallengeTTL and ChallengeMaxAttempts bound the second step of a login.
	ChallengeTTL         = 5 * time.Minute
	ChallengeMaxAttempts = 5
	// MFAIssuer is the name the authenticator app shows above the code.
	MFAIssuer = "omni"
)

// ChallengeMode says what the second step of a login does.
type ChallengeMode string

// Modes of a challenge.
const (
	// ChallengeVerify asks the code of an enabled app.
	ChallengeVerify ChallengeMode = "verify"
	// ChallengeEnroll sets the app up first: a company requires it and the person has none.
	ChallengeEnroll ChallengeMode = "enroll"
)

// NewTOTPSecret returns a random secret.
func NewTOTPSecret() ([]byte, error) {
	s := make([]byte, TOTPSecretBytes)
	if _, err := rand.Read(s); err != nil {
		return nil, fmt.Errorf("identity: totp secret: %w", err)
	}
	return s, nil
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// SecretText is the secret as people type it into an app: base32 in groups of four.
func SecretText(secret []byte) string {
	raw := b32.EncodeToString(secret)
	var b strings.Builder
	for i, r := range raw {
		if i > 0 && i%4 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// OTPAuthURL is the otpauth:// link the QR code carries (Key Uri Format of Google
// Authenticator): issuer omni, label the email.
func OTPAuthURL(secret []byte, email string) string {
	label := url.PathEscape(MFAIssuer + ":" + email)
	q := url.Values{}
	q.Set("secret", b32.EncodeToString(secret))
	q.Set("issuer", MFAIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(TOTPDigits))
	q.Set("period", fmt.Sprint(int(TOTPStep/time.Second)))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// TOTPStepAt is the step number of t.
func TOTPStepAt(t time.Time) int64 { return t.Unix() / int64(TOTPStep/time.Second) }

// TOTPCode is the code of secret at step (RFC 4226 §5.3 dynamic truncation).
func TOTPCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step)) //nolint:gosec // steps are positive
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", TOTPDigits, v%1_000_000)
}

// NormalizeCode keeps the digits of a typed app code ("123 456" → "123456"). ok is false
// unless exactly TOTPDigits digits remain.
func NormalizeCode(code string) (string, bool) {
	var b strings.Builder
	for _, r := range code {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-':
		default:
			return "", false
		}
	}
	s := b.String()
	return s, len(s) == TOTPDigits
}

// MatchTOTP returns the step that code matches at now, within TOTPSkew steps, comparing in
// constant time. ok is false when none matches. The caller accepts it only if the step is
// later than the last one used (§5.1).
func MatchTOTP(secret []byte, code string, now time.Time) (step int64, ok bool) {
	code, valid := NormalizeCode(code)
	if !valid {
		return 0, false
	}
	cur := TOTPStepAt(now)
	for d := int64(-TOTPSkew); d <= TOTPSkew; d++ {
		if subtle.ConstantTimeCompare([]byte(TOTPCode(secret, cur+d)), []byte(code)) == 1 {
			step, ok = cur+d, true
		}
	}
	return step, ok
}

// backupAlphabet has no 0/O, 1/I/L: the codes are read off paper.
const backupAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

// NewBackupCodes returns BackupCodeCount distinct codes of BackupCodeLen characters, shown
// as two groups ("ABCDE-FGHJK").
func NewBackupCodes() ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, BackupCodeCount)
	for len(out) < BackupCodeCount {
		b := make([]byte, BackupCodeLen)
		if _, err := rand.Read(b); err != nil {
			return nil, fmt.Errorf("identity: backup codes: %w", err)
		}
		for i := range b {
			// 31 letters: 256 % 31 = 8, the bias is below 1% per character and the codes are
			// single use behind a rate limit.
			b[i] = backupAlphabet[int(b[i])%len(backupAlphabet)]
		}
		c := string(b)
		if seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c[:BackupCodeLen/2]+"-"+c[BackupCodeLen/2:])
	}
	return out, nil
}

// NormalizeBackupCode turns a typed code into its stored form: upper case, without spaces
// or dashes. ok is false when it cannot be a backup code.
func NormalizeBackupCode(code string) (string, bool) {
	var b strings.Builder
	for _, r := range strings.ToUpper(code) {
		switch {
		case r == ' ' || r == '-':
		case strings.ContainsRune(backupAlphabet, r):
			b.WriteRune(r)
		default:
			return "", false
		}
	}
	s := b.String()
	return s, len(s) == BackupCodeLen
}

// HashBackupCode is the stored hash of a normalized code, salted with the user id so two
// people's equal codes never share a hash.
func HashBackupCode(userID [16]byte, normalized string) []byte {
	h := sha256.New()
	h.Write([]byte("omni.mfa.backup.v1"))
	h.Write(userID[:])
	h.Write([]byte(normalized))
	return h.Sum(nil)
}

// PasswordFingerprint binds a challenge to the password it was created with: a reset or a
// change makes the challenge useless (§5.5). It is a hash of the stored Argon2id hash.
func PasswordFingerprint(passwordHash string) []byte {
	sum := sha256.Sum256([]byte("omni.mfa.challenge.v1:" + passwordHash))
	return sum[:16]
}

// MFAStatus is what the person sees of their two-step sign-in.
type MFAStatus struct {
	Enabled         bool
	Pending         bool
	BackupCodesLeft int
	// Passkeys counts the person's passkeys (spec 0046): one is enough for a company
	// that requires two steps.
	Passkeys int
	// RequiredBy are the ids of the person's companies that require it.
	RequiredBy []string
}

// MFASetup is what the person needs to add the account to an app.
type MFASetup struct {
	OTPAuthURL string
	Secret     string
	QRSVG      string
}
