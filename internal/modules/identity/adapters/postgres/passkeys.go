package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Passkeys is the passkey repository (spec 0046).
type Passkeys struct{}

var _ app.PasskeyStore = Passkeys{}

func toPasskey(r sqlcgen.UserPasskey) app.PasskeyRecord {
	return app.PasskeyRecord{
		Passkey: domain.Passkey{
			ID: r.ID, UserID: r.UserID, Name: r.Name, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt,
			BackupEligible: r.BackupEligible, BackupState: r.BackupState,
		},
		CredentialID: r.CredentialID, Record: r.Record, SignCount: uint32(r.SignCount), //nolint:gosec // stored from a uint32
	}
}

// Insert stores a passkey; domain.ErrPasskeyInvalid when its credential is stored already.
func (Passkeys) Insert(ctx context.Context, p app.NewPasskey, now time.Time) error {
	_, err := run(ctx, "insert passkey", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		err := q.InsertPasskey(ctx, sqlcgen.InsertPasskeyParams{
			ID: p.ID, UserID: p.UserID, CredentialID: p.CredentialID, Record: p.Record, SignCount: int64(p.SignCount),
			Aaguid: p.AAGUID, BackupEligible: p.BackupEligible, BackupState: p.BackupState, Name: p.Name, Now: now,
		})
		if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return struct{}{}, domain.ErrPasskeyInvalid
		}
		return struct{}{}, err
	})
	return err
}

// List returns the passkeys of userID, oldest first.
func (Passkeys) List(ctx context.Context, userID uuid.UUID) ([]app.PasskeyRecord, error) {
	return run(ctx, "list passkeys", func(ctx context.Context, q *sqlcgen.Queries) ([]app.PasskeyRecord, error) {
		rows, err := q.ListPasskeys(ctx, userID)
		out := make([]app.PasskeyRecord, len(rows))
		for i, r := range rows {
			out[i] = toPasskey(r)
		}
		return out, err
	})
}

// ByCredential returns the passkey of a credential id.
func (Passkeys) ByCredential(ctx context.Context, credentialID []byte) (app.PasskeyRecord, error) {
	return run(ctx, "get passkey", func(ctx context.Context, q *sqlcgen.Queries) (app.PasskeyRecord, error) {
		r, err := q.GetPasskeyByCredential(ctx, credentialID)
		if errors.Is(err, pgx.ErrNoRows) {
			return app.PasskeyRecord{}, domain.ErrPasskeyNotFound
		}
		return toPasskey(r), err
	})
}

// Count returns how many passkeys userID has.
func (Passkeys) Count(ctx context.Context, userID uuid.UUID) (int, error) {
	return run(ctx, "count passkeys", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
		n, err := q.CountPasskeys(ctx, userID)
		return int(n), err
	})
}

// Use stores the new counter if the stored one is still oldCount.
func (Passkeys) Use(ctx context.Context, id uuid.UUID, oldCount, newCount uint32, backupState bool, now time.Time) (bool, error) {
	return run(ctx, "use passkey", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.UsePasskey(ctx, sqlcgen.UsePasskeyParams{ID: id, OldCount: int64(oldCount), NewCount: int64(newCount), BackupState: backupState, Now: now})
		return n == 1, err
	})
}

// Rename changes the name of a passkey of userID.
func (Passkeys) Rename(ctx context.Context, userID, id uuid.UUID, name string) (domain.Passkey, error) {
	return run(ctx, "rename passkey", func(ctx context.Context, q *sqlcgen.Queries) (domain.Passkey, error) {
		r, err := q.RenamePasskey(ctx, sqlcgen.RenamePasskeyParams{Name: name, ID: id, UserID: userID})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Passkey{}, domain.ErrPasskeyNotFound
		}
		return toPasskey(r).Passkey, err
	})
}

// Delete removes one passkey of userID.
func (Passkeys) Delete(ctx context.Context, userID, id uuid.UUID) (bool, error) {
	return run(ctx, "delete passkey", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.DeletePasskey(ctx, sqlcgen.DeletePasskeyParams{ID: id, UserID: userID})
		return n == 1, err
	})
}

// DeleteAll removes every passkey of userID.
func (Passkeys) DeleteAll(ctx context.Context, userID uuid.UUID) (int64, error) {
	return run(ctx, "delete passkeys", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteUserPasskeys(ctx, userID)
	})
}

// LockUser locks the row of userID until the transaction ends.
func (Passkeys) LockUser(ctx context.Context, userID uuid.UUID) error {
	_, err := run(ctx, "lock user for passkeys", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.LockUserForDevices(ctx, userID)
	})
	return err
}

// InsertChallenge stores a ceremony.
func (Passkeys) InsertChallenge(ctx context.Context, c app.NewWebAuthnChallenge, now time.Time) error {
	var user *uuid.UUID
	if c.UserID != uuid.Nil {
		user = &c.UserID
	}
	_, err := run(ctx, "insert webauthn challenge", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.InsertWebAuthnChallenge(ctx, sqlcgen.InsertWebAuthnChallengeParams{
			ID: c.ID, TokenHash: c.TokenHash, UserID: user, Purpose: string(c.Purpose), Session: c.Session, Now: now, ExpiresAt: c.ExpiresAt,
		})
	})
	return err
}

// TakeChallenge deletes and returns an unexpired ceremony of purpose.
func (Passkeys) TakeChallenge(ctx context.Context, tokenHash []byte, purpose domain.WebAuthnPurpose, now time.Time) (app.WebAuthnChallenge, error) {
	return run(ctx, "take webauthn challenge", func(ctx context.Context, q *sqlcgen.Queries) (app.WebAuthnChallenge, error) {
		r, err := q.TakeWebAuthnChallenge(ctx, sqlcgen.TakeWebAuthnChallengeParams{TokenHash: tokenHash, Purpose: string(purpose), Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			return app.WebAuthnChallenge{}, domain.ErrPasskeyInvalid
		}
		if err != nil {
			return app.WebAuthnChallenge{}, err
		}
		out := app.WebAuthnChallenge{Session: r.Session}
		if r.UserID != nil {
			out.UserID = *r.UserID
		}
		return out, nil
	})
}

// DeleteExpiredChallenges removes the ceremonies nobody finished.
func (Passkeys) DeleteExpiredChallenges(ctx context.Context, now time.Time) (int64, error) {
	return run(ctx, "delete expired webauthn challenges", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteExpiredWebAuthnChallenges(ctx, now)
	})
}
