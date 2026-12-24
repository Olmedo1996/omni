package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// MFA is the two-step sign-in repository (spec 0036).
type MFA struct{}

var _ app.MFAStore = MFA{}

// Get returns ok=false when the person never started a setup.
func (MFA) Get(ctx context.Context, userID uuid.UUID) (app.MFARecord, bool, error) {
	type out struct {
		r  app.MFARecord
		ok bool
	}
	o, err := run(ctx, "get mfa", func(ctx context.Context, q *sqlcgen.Queries) (out, error) {
		r, err := q.GetUserMFA(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return out{}, nil
		}
		if err != nil {
			return out{}, err
		}
		return out{ok: true, r: app.MFARecord{
			UserID: r.UserID, SecretCiphertext: r.SecretCiphertext, SecretKeyID: r.SecretKeyID,
			Enabled: r.EnabledAt != nil, LastUsedStep: r.LastUsedStep,
		}}, nil
	})
	return o.r, o.ok, err
}

// UpsertPending stores a pending secret; false if the person has it enabled.
func (MFA) UpsertPending(ctx context.Context, userID uuid.UUID, ciphertext []byte, keyID int16, now time.Time) (bool, error) {
	return run(ctx, "upsert pending mfa", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.UpsertPendingMFA(ctx, sqlcgen.UpsertPendingMFAParams{UserID: userID, SecretCiphertext: ciphertext, SecretKeyID: keyID, Now: now})
		return n == 1, err
	})
}

// UseStep accepts step if it is later than the last one accepted.
func (MFA) UseStep(ctx context.Context, userID uuid.UUID, step int64, enabled bool, now time.Time) (bool, error) {
	return run(ctx, "use mfa step", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.UseMFAStep(ctx, sqlcgen.UseMFAStepParams{Step: step, Now: now, UserID: userID, Enabled: enabled})
		return n == 1, err
	})
}

// Enable turns a pending record on.
func (MFA) Enable(ctx context.Context, userID uuid.UUID, now time.Time) (bool, error) {
	return run(ctx, "enable mfa", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.EnableMFA(ctx, sqlcgen.EnableMFAParams{Now: now, UserID: userID})
		return n == 1, err
	})
}

// Delete removes the record, its backup codes and its challenges.
func (MFA) Delete(ctx context.Context, userID uuid.UUID) (bool, error) {
	return run(ctx, "delete mfa", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		if err := q.DeleteBackupCodes(ctx, userID); err != nil {
			return false, err
		}
		if err := q.DeleteUserMFAChallenges(ctx, userID); err != nil {
			return false, err
		}
		// Spec 0046: a remembered device skips a second step that no longer exists.
		if _, err := q.DeleteTrustedDevicesExcept(ctx, sqlcgen.DeleteTrustedDevicesExceptParams{UserID: userID, Keep: uuid.Nil}); err != nil {
			return false, err
		}
		n, err := q.DeleteUserMFA(ctx, userID)
		return n == 1, err
	})
}

// ReplaceBackupCodes stores hashes as the only codes of userID.
func (MFA) ReplaceBackupCodes(ctx context.Context, userID uuid.UUID, hashes [][]byte, ids []uuid.UUID, now time.Time) error {
	_, err := run(ctx, "replace backup codes", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		if err := q.DeleteBackupCodes(ctx, userID); err != nil {
			return struct{}{}, err
		}
		for i, h := range hashes {
			if err := q.InsertBackupCode(ctx, sqlcgen.InsertBackupCodeParams{ID: ids[i], UserID: userID, CodeHash: h, Now: now}); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

// UseBackupCode spends an unused code.
func (MFA) UseBackupCode(ctx context.Context, userID uuid.UUID, hash []byte, now time.Time) (bool, error) {
	return run(ctx, "use backup code", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.UseBackupCode(ctx, sqlcgen.UseBackupCodeParams{Now: now, UserID: userID, CodeHash: hash})
		return n == 1, err
	})
}

// CountBackupCodes counts the unused codes.
func (MFA) CountBackupCodes(ctx context.Context, userID uuid.UUID) (int, error) {
	return run(ctx, "count backup codes", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
		n, err := q.CountUnusedBackupCodes(ctx, userID)
		return int(n), err
	})
}

// InsertChallenge stores the second step of a login.
func (MFA) InsertChallenge(ctx context.Context, c app.NewMFAChallenge, now time.Time) error {
	_, err := run(ctx, "insert mfa challenge", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		p := sqlcgen.InsertMFAChallengeParams{
			TokenHash: c.TokenHash, UserID: c.UserID, Mode: string(c.Mode), PasswordFingerprint: c.PasswordFingerprint,
			Now: now, ExpiresAt: c.ExpiresAt,
		}
		if c.UserAgent != "" {
			ua := c.UserAgent
			p.UserAgent = &ua
		}
		if c.IP.IsValid() {
			ip := c.IP.Unmap()
			p.Ip = &ip
		}
		return struct{}{}, q.InsertMFAChallenge(ctx, p)
	})
	return err
}

// SpendChallenge counts a try and returns the challenge.
func (MFA) SpendChallenge(ctx context.Context, tokenHash []byte, now time.Time) (app.MFAChallenge, error) {
	return run(ctx, "spend mfa challenge", func(ctx context.Context, q *sqlcgen.Queries) (app.MFAChallenge, error) {
		r, err := q.SpendMFAChallengeAttempt(ctx, sqlcgen.SpendMFAChallengeAttemptParams{TokenHash: tokenHash, MaxAttempts: domain.ChallengeMaxAttempts, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return app.MFAChallenge{}, domain.ErrMFAChallengeExpired
		}
		return app.MFAChallenge{UserID: r.UserID, Mode: domain.ChallengeMode(r.Mode), PasswordFingerprint: r.PasswordFingerprint}, err
	})
}

// GetChallenge returns the challenge without counting a try.
func (MFA) GetChallenge(ctx context.Context, tokenHash []byte, now time.Time) (app.MFAChallenge, error) {
	return run(ctx, "get mfa challenge", func(ctx context.Context, q *sqlcgen.Queries) (app.MFAChallenge, error) {
		r, err := q.GetMFAChallenge(ctx, sqlcgen.GetMFAChallengeParams{TokenHash: tokenHash, MaxAttempts: domain.ChallengeMaxAttempts, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return app.MFAChallenge{}, domain.ErrMFAChallengeExpired
		}
		return app.MFAChallenge{UserID: r.UserID, Mode: domain.ChallengeMode(r.Mode), PasswordFingerprint: r.PasswordFingerprint}, err
	})
}

// DeleteChallenge consumes a challenge.
func (MFA) DeleteChallenge(ctx context.Context, tokenHash []byte) (bool, error) {
	return run(ctx, "delete mfa challenge", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.DeleteMFAChallenge(ctx, tokenHash)
		return n == 1, err
	})
}

// DeleteUserChallenges removes the challenges of userID.
func (MFA) DeleteUserChallenges(ctx context.Context, userID uuid.UUID) error {
	_, err := run(ctx, "delete user mfa challenges", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.DeleteUserMFAChallenges(ctx, userID)
	})
	return err
}

// DeleteExpiredChallenges removes expired challenges (daily cleanup).
func (MFA) DeleteExpiredChallenges(ctx context.Context, now time.Time) (int64, error) {
	return run(ctx, "delete expired mfa challenges", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteExpiredMFAChallenges(ctx, now)
	})
}

// EnabledAmong returns which of ids have two-step sign-in on.
func (MFA) EnabledAmong(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	return run(ctx, "list mfa enabled", func(ctx context.Context, q *sqlcgen.Queries) (map[uuid.UUID]bool, error) {
		rows, err := q.ListMFAEnabled(ctx, ids)
		out := make(map[uuid.UUID]bool, len(rows))
		for _, id := range rows {
			out[id] = true
		}
		return out, err
	})
}

// ListToReencrypt returns secrets sealed with another key than currentKeyID.
func (MFA) ListToReencrypt(ctx context.Context, currentKeyID int16, limit int32) ([]app.MFARecord, error) {
	return run(ctx, "list mfa secrets to reencrypt", func(ctx context.Context, q *sqlcgen.Queries) ([]app.MFARecord, error) {
		rows, err := q.ListMFASecretsToReencrypt(ctx, sqlcgen.ListMFASecretsToReencryptParams{CurrentKeyID: currentKeyID, MaxRows: limit})
		out := make([]app.MFARecord, len(rows))
		for i, r := range rows {
			out[i] = app.MFARecord{UserID: r.UserID, SecretCiphertext: r.SecretCiphertext, SecretKeyID: r.SecretKeyID}
		}
		return out, err
	})
}

// ReplaceSecret re-seals a secret if it is still sealed with oldKeyID.
func (MFA) ReplaceSecret(ctx context.Context, userID uuid.UUID, ciphertext []byte, keyID, oldKeyID int16) (bool, error) {
	return run(ctx, "replace mfa secret", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.ReplaceMFASecret(ctx, sqlcgen.ReplaceMFASecretParams{SecretCiphertext: ciphertext, SecretKeyID: keyID, UserID: userID, OldKeyID: oldKeyID})
		return n == 1, err
	})
}

// ---- spec 0046: remembered devices ----

// InsertDevice stores a device and keeps the newest keep of the person.
func (MFA) InsertDevice(ctx context.Context, d app.NewTrustedDevice, keep int, now time.Time) error {
	_, err := run(ctx, "insert trusted device", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		if err := q.LockUserForDevices(ctx, d.UserID); err != nil {
			return struct{}{}, err
		}
		if err := q.InsertTrustedDevice(ctx, sqlcgen.InsertTrustedDeviceParams{
			ID: d.ID, UserID: d.UserID, TokenHash: d.TokenHash, Label: d.Label, Now: now, ExpiresAt: d.ExpiresAt,
		}); err != nil {
			return struct{}{}, err
		}
		_, err := q.PruneTrustedDevices(ctx, sqlcgen.PruneTrustedDevicesParams{UserID: d.UserID, Keep: int32(keep)}) //nolint:gosec // keep is a small constant
		return struct{}{}, err
	})
	return err
}

// FindDevice returns the unexpired device of tokenHash.
func (MFA) FindDevice(ctx context.Context, tokenHash []byte, now time.Time) (domain.TrustedDevice, error) {
	return run(ctx, "find trusted device", func(ctx context.Context, q *sqlcgen.Queries) (domain.TrustedDevice, error) {
		r, err := q.GetTrustedDevice(ctx, sqlcgen.GetTrustedDeviceParams{TokenHash: tokenHash, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.TrustedDevice{}, domain.ErrDeviceNotFound
		}
		if err != nil {
			return domain.TrustedDevice{}, err
		}
		return domain.TrustedDevice{ID: r.ID, UserID: r.UserID, Label: r.Label, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt, ExpiresAt: r.ExpiresAt}, nil
	})
}

// TouchDevice records a use.
func (MFA) TouchDevice(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := run(ctx, "touch trusted device", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.TouchTrustedDevice(ctx, sqlcgen.TouchTrustedDeviceParams{ID: id, Now: now})
	})
	return err
}

// ListDevices returns the unexpired devices of userID, the latest use first.
func (MFA) ListDevices(ctx context.Context, userID uuid.UUID, now time.Time) ([]domain.TrustedDevice, error) {
	return run(ctx, "list trusted devices", func(ctx context.Context, q *sqlcgen.Queries) ([]domain.TrustedDevice, error) {
		rows, err := q.ListTrustedDevices(ctx, sqlcgen.ListTrustedDevicesParams{UserID: userID, Now: now})
		out := make([]domain.TrustedDevice, 0, len(rows))
		for _, r := range rows {
			out = append(out, domain.TrustedDevice{ID: r.ID, UserID: r.UserID, Label: r.Label, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt, ExpiresAt: r.ExpiresAt})
		}
		return out, err
	})
}

// DeleteDevice forgets one device of userID.
func (MFA) DeleteDevice(ctx context.Context, userID, id uuid.UUID) (bool, error) {
	return run(ctx, "delete trusted device", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.DeleteTrustedDevice(ctx, sqlcgen.DeleteTrustedDeviceParams{UserID: userID, ID: id})
		return n == 1, err
	})
}

// DeleteDevices forgets every device of userID but keep.
func (MFA) DeleteDevices(ctx context.Context, userID, keep uuid.UUID) (int64, error) {
	return run(ctx, "delete trusted devices", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteTrustedDevicesExcept(ctx, sqlcgen.DeleteTrustedDevicesExceptParams{UserID: userID, Keep: keep})
	})
}

// DeleteExpiredDevices removes devices past their 30 days.
func (MFA) DeleteExpiredDevices(ctx context.Context, now time.Time) (int64, error) {
	return run(ctx, "delete expired trusted devices", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteExpiredTrustedDevices(ctx, now)
	})
}
