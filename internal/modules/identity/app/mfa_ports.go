package app

import (
	"context"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// MFARecord is the two-step sign-in of a person (user_mfa).
type MFARecord struct {
	UserID           uuid.UUID
	SecretCiphertext []byte
	SecretKeyID      int16
	Enabled          bool
	LastUsedStep     int64
}

// NewMFAChallenge is the second step of a login to store; only the hash of its token.
type NewMFAChallenge struct {
	TokenHash           []byte
	UserID              uuid.UUID
	Mode                domain.ChallengeMode
	PasswordFingerprint []byte
	UserAgent           string
	IP                  netip.Addr
	ExpiresAt           time.Time
}

// NewTrustedDevice is a device to remember (spec 0046).
type NewTrustedDevice struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash []byte
	Label     string
	ExpiresAt time.Time
}

// MFAChallenge is a stored second step.
type MFAChallenge struct {
	UserID              uuid.UUID
	Mode                domain.ChallengeMode
	PasswordFingerprint []byte
}

// MFAStore is the two-step sign-in repository. Every method runs in the transaction of ctx.
type MFAStore interface {
	// Get returns ok=false when the person never started a setup.
	Get(ctx context.Context, userID uuid.UUID) (MFARecord, bool, error)
	// UpsertPending stores a new pending secret, replacing a pending one. false if the
	// person has it enabled.
	UpsertPending(ctx context.Context, userID uuid.UUID, ciphertext []byte, keyID int16, now time.Time) (bool, error)
	// UseStep accepts step for a record in the state enabled says, if it is later than the
	// last one accepted. false otherwise (§5.1, §6).
	UseStep(ctx context.Context, userID uuid.UUID, step int64, enabled bool, now time.Time) (bool, error)
	// Enable turns a pending record on. false if it was not pending.
	Enable(ctx context.Context, userID uuid.UUID, now time.Time) (bool, error)
	// Delete removes the record, the backup codes, the challenges and the remembered
	// devices (spec 0046). false if none.
	Delete(ctx context.Context, userID uuid.UUID) (bool, error)
	// ReplaceBackupCodes stores hashes as the only codes of userID.
	ReplaceBackupCodes(ctx context.Context, userID uuid.UUID, hashes [][]byte, ids []uuid.UUID, now time.Time) error
	// UseBackupCode spends an unused code. false if there is none with that hash.
	UseBackupCode(ctx context.Context, userID uuid.UUID, hash []byte, now time.Time) (bool, error)
	CountBackupCodes(ctx context.Context, userID uuid.UUID) (int, error)
	InsertChallenge(ctx context.Context, c NewMFAChallenge, now time.Time) error
	// SpendChallenge counts one try and returns the challenge, or
	// domain.ErrMFAChallengeExpired when it is unknown, expired or out of tries.
	SpendChallenge(ctx context.Context, tokenHash []byte, now time.Time) (MFAChallenge, error)
	// GetChallenge is SpendChallenge without counting a try.
	GetChallenge(ctx context.Context, tokenHash []byte, now time.Time) (MFAChallenge, error)
	// DeleteChallenge consumes it. false if it was gone.
	DeleteChallenge(ctx context.Context, tokenHash []byte) (bool, error)
	DeleteUserChallenges(ctx context.Context, userID uuid.UUID) error
	DeleteExpiredChallenges(ctx context.Context, now time.Time) (int64, error)

	// Spec 0046: remembered devices.

	// InsertDevice stores a device and keeps only the newest keep of the person, under a
	// lock of the person's row.
	InsertDevice(ctx context.Context, d NewTrustedDevice, keep int, now time.Time) error
	// FindDevice returns the unexpired device of tokenHash, or domain.ErrDeviceNotFound.
	FindDevice(ctx context.Context, tokenHash []byte, now time.Time) (domain.TrustedDevice, error)
	TouchDevice(ctx context.Context, id uuid.UUID, now time.Time) error
	ListDevices(ctx context.Context, userID uuid.UUID, now time.Time) ([]domain.TrustedDevice, error)
	// DeleteDevice forgets one device of userID. false if there is none.
	DeleteDevice(ctx context.Context, userID, id uuid.UUID) (bool, error)
	// DeleteDevices forgets every device of userID but keep (uuid.Nil: all).
	DeleteDevices(ctx context.Context, userID, keep uuid.UUID) (int64, error)
	DeleteExpiredDevices(ctx context.Context, now time.Time) (int64, error)
	// EnabledAmong returns which of ids have it on.
	EnabledAmong(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
	// ListToReencrypt and ReplaceSecret re-seal secrets of old keys (spec 0023 §4).
	ListToReencrypt(ctx context.Context, currentKeyID int16, limit int32) ([]MFARecord, error)
	ReplaceSecret(ctx context.Context, userID uuid.UUID, ciphertext []byte, keyID, oldKeyID int16) (bool, error)
}

// Keyring seals the TOTP secrets (*credcrypt.Keyring).
type Keyring interface {
	Seal(plaintext, aad []byte) (blob []byte, keyID int16, err error)
	Open(blob, aad []byte, keyID int16) ([]byte, error)
	CurrentID() int16
}

// MFAPolicy returns the companies of userID that require two-step sign-in (the sso module,
// set at boot with SetMFAPolicy). It opens its own transaction: never call it inside one.
type MFAPolicy func(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)

// QRRenderer draws text as an SVG QR code.
type QRRenderer func(text string) (string, error)

// Emails of spec 0036: notices without a link token.
const (
	EmailMFAEnabled        EmailKind = "mfa_enabled"
	EmailMFADisabled       EmailKind = "mfa_disabled"
	EmailMFAReset          EmailKind = "mfa_reset"
	EmailMFABackupCodeUsed EmailKind = "mfa_backup_code_used"
)

// Rate limit policies of spec 0036 §7.
const (
	// PolicyMFAVerifyIP bounds the second step of a login and its setup, per client.
	PolicyMFAVerifyIP = "mfa_verify_ip"
	// PolicyMFAProfileUser bounds start, verify, disable and new backup codes, per person.
	PolicyMFAProfileUser = "mfa_profile_user"
)
