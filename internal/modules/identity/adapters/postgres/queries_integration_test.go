//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

// These tests run the spec 0003 queries as the application user (omni_app): they also
// prove it can read and write the new global tables.

var t0 = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

func hash(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

func insertUser(t *testing.T, q *sqlcgen.Queries, email string) sqlcgen.InsertUserIfAbsentRow {
	t.Helper()
	u, err := q.InsertUserIfAbsent(context.Background(), sqlcgen.InsertUserIfAbsentParams{
		ID: id.New(), Email: email, DisplayName: "Ana", Locale: "es", TimeZone: "Europe/Madrid", Now: t0,
	})
	require.NoError(t, err)
	return u
}

func TestQueries_InsertUserIfAbsent(t *testing.T) {
	ctx := context.Background()
	q := sqlcgen.New(testdb.NewMigrated(t).AppPool)

	u := insertUser(t, q, "ana@example.com")
	require.Nil(t, u.EmailVerifiedAt)
	require.Equal(t, "Europe/Madrid", u.TimeZone)

	_, err := q.InsertUserIfAbsent(ctx, sqlcgen.InsertUserIfAbsentParams{
		ID: id.New(), Email: "ANA@example.com", DisplayName: "Other", Locale: "en", TimeZone: "UTC", Now: t0,
	})
	require.ErrorIs(t, err, pgx.ErrNoRows, "same email in another case is a conflict")

	got, err := q.GetUserByEmail(ctx, "Ana@Example.com")
	require.NoError(t, err)
	require.Equal(t, u.ID, got.ID)
	require.Equal(t, "Ana", got.DisplayName, "the existing user is untouched")
}

func TestQueries_LocaleCheck(t *testing.T) {
	q := sqlcgen.New(testdb.NewMigrated(t).AppPool)
	_, err := q.InsertUserIfAbsent(context.Background(), sqlcgen.InsertUserIfAbsentParams{
		ID: id.New(), Email: "a@example.com", DisplayName: "A", Locale: "fr", TimeZone: "UTC", Now: t0,
	})
	require.Error(t, err)
}

func TestQueries_LocalIdentityAndPasswordUpdates(t *testing.T) {
	ctx := context.Background()
	q := sqlcgen.New(testdb.NewMigrated(t).AppPool)
	u := insertUser(t, q, "ana@example.com")
	insert := sqlcgen.InsertLocalIdentityParams{ID: id.New(), UserID: u.ID, Subject: u.ID.String(), PasswordHash: ptr("h1"), Now: t0}
	require.NoError(t, q.InsertLocalIdentity(ctx, insert))
	insert.ID = id.New()
	require.NoError(t, q.InsertLocalIdentity(ctx, insert), "a second local identity is a no-op")

	li, err := q.GetLocalIdentityByUserID(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, "h1", *li.PasswordHash)

	// Rehash and change only apply on the hash that was read.
	n, err := q.RehashPassword(ctx, sqlcgen.RehashPasswordParams{PasswordHash: ptr("h1b"), Now: t0.Add(time.Hour), UserID: u.ID, OldHash: ptr("stale")})
	require.NoError(t, err)
	require.Zero(t, n)
	n, err = q.RehashPassword(ctx, sqlcgen.RehashPasswordParams{PasswordHash: ptr("h1b"), Now: t0.Add(time.Hour), UserID: u.ID, OldHash: ptr("h1")})
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	li, err = q.GetLocalIdentityByUserID(ctx, u.ID)
	require.NoError(t, err)
	require.True(t, li.PasswordChangedAt.Equal(t0), "a rehash is not a password change")

	n, err = q.ChangePasswordHash(ctx, sqlcgen.ChangePasswordHashParams{PasswordHash: ptr("h2"), Now: t0.Add(2 * time.Hour), UserID: u.ID, OldHash: ptr("h1")})
	require.NoError(t, err)
	require.Zero(t, n, "the hash changed since it was read")
	n, err = q.UpdatePasswordHash(ctx, sqlcgen.UpdatePasswordHashParams{PasswordHash: ptr("h3"), Now: t0.Add(3 * time.Hour), UserID: u.ID})
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	changed, err := q.LockLocalIdentity(ctx, u.ID)
	require.NoError(t, err)
	require.True(t, changed.Equal(t0.Add(3*time.Hour)))
}

func TestQueries_SessionLifecycle(t *testing.T) {
	ctx := context.Background()
	q := sqlcgen.New(testdb.NewMigrated(t).AppPool)
	u := insertUser(t, q, "ana@example.com")
	ip := netip.MustParseAddr("203.0.113.7")
	s1, s2 := id.New(), id.New()
	for _, s := range []uuid.UUID{s1, s2} {
		require.NoError(t, q.InsertSession(ctx, sqlcgen.InsertSessionParams{
			ID: s, TokenHash: hash(s.String()), UserID: u.ID, UserAgent: ptr("Firefox"), Ip: &ip, Now: t0,
		}))
	}
	active := func(now time.Time) error {
		_, err := q.GetActiveSessionByTokenHash(ctx, sqlcgen.GetActiveSessionByTokenHashParams{
			TokenHash: hash(s1.String()), IdleSince: now.Add(-7 * 24 * time.Hour), CreatedSince: now.Add(-30 * 24 * time.Hour),
		})
		return err
	}
	require.NoError(t, active(t0.Add(time.Hour)))
	require.ErrorIs(t, active(t0.Add(8*24*time.Hour)), pgx.ErrNoRows, "idle for more than 7 days")

	// Touch only writes when last_seen_at is older than the threshold.
	require.NoError(t, q.TouchSession(ctx, sqlcgen.TouchSessionParams{ID: s1, Now: t0.Add(30 * time.Second), TouchBefore: t0.Add(-30 * time.Second)}))
	row, err := q.GetActiveSessionByTokenHash(ctx, sqlcgen.GetActiveSessionByTokenHashParams{TokenHash: hash(s1.String()), IdleSince: t0.Add(-time.Hour), CreatedSince: t0.Add(-time.Hour)})
	require.NoError(t, err)
	require.True(t, row.LastSeenAt.Equal(t0), "not touched within the minute")
	require.NoError(t, q.TouchSession(ctx, sqlcgen.TouchSessionParams{ID: s1, Now: t0.Add(6 * 24 * time.Hour), TouchBefore: t0.Add(6*24*time.Hour - time.Minute)}))
	require.NoError(t, active(t0.Add(8*24*time.Hour)), "touched: still active")
	require.ErrorIs(t, active(t0.Add(31*24*time.Hour)), pgx.ErrNoRows, "older than 30 days")

	// Revoking a session of another user does nothing; twice is like once.
	n, err := q.RevokeSession(ctx, sqlcgen.RevokeSessionParams{ID: s2, UserID: uuid.New(), Now: t0})
	require.NoError(t, err)
	require.Zero(t, n)

	list, err := q.ListActiveSessions(ctx, sqlcgen.ListActiveSessionsParams{UserID: u.ID, IdleSince: t0.Add(-time.Hour), CreatedSince: t0.Add(-time.Hour)})
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, "203.0.113.7", list[0].Ip.String())

	require.NoError(t, q.RevokeUserSessions(ctx, sqlcgen.RevokeUserSessionsParams{UserID: u.ID, Keep: s1, Now: t0.Add(time.Hour)}))
	list, err = q.ListActiveSessions(ctx, sqlcgen.ListActiveSessionsParams{UserID: u.ID, IdleSince: t0.Add(-time.Hour), CreatedSince: t0.Add(-time.Hour)})
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, s1, list[0].ID)
	require.NoError(t, q.RevokeUserSessions(ctx, sqlcgen.RevokeUserSessionsParams{UserID: u.ID, Keep: uuid.Nil, Now: t0.Add(time.Hour)}))

	// Retention: revoked more than 30 days ago.
	n, err = q.DeleteExpiredSessions(ctx, sqlcgen.DeleteExpiredSessionsParams{Before: t0, IdleBefore: t0.Add(-7 * 24 * time.Hour), CreatedBefore: t0.Add(-30 * 24 * time.Hour)})
	require.NoError(t, err)
	require.Zero(t, n)
	n, err = q.DeleteExpiredSessions(ctx, sqlcgen.DeleteExpiredSessionsParams{Before: t0.Add(2 * time.Hour), IdleBefore: t0.Add(-7 * 24 * time.Hour), CreatedBefore: t0.Add(-30 * 24 * time.Hour)})
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
}

func TestQueries_Tokens(t *testing.T) {
	ctx := context.Background()
	q := sqlcgen.New(testdb.NewMigrated(t).AppPool)
	u := insertUser(t, q, "ana@example.com")
	issue := func(tok, purpose string, ttl time.Duration) {
		require.NoError(t, q.InvalidateUnusedTokens(ctx, sqlcgen.InvalidateUnusedTokensParams{UserID: u.ID, Purpose: purpose, Now: t0}))
		require.NoError(t, q.InsertToken(ctx, sqlcgen.InsertTokenParams{ID: id.New(), UserID: u.ID, Purpose: purpose, TokenHash: hash(tok), ExpiresAt: t0.Add(ttl), Now: t0}))
	}
	consume := func(tok, purpose string, now time.Time) error {
		got, err := q.ConsumeToken(ctx, sqlcgen.ConsumeTokenParams{TokenHash: hash(tok), Purpose: purpose, Now: now})
		if err == nil {
			require.Equal(t, u.ID, got)
		}
		return err
	}
	issue("old", "email_verification", 24*time.Hour)
	issue("new", "email_verification", 24*time.Hour)
	require.ErrorIs(t, consume("old", "email_verification", t0), pgx.ErrNoRows, "a newer link spends the old one")
	require.ErrorIs(t, consume("new", "password_reset", t0), pgx.ErrNoRows, "other purpose")
	require.ErrorIs(t, consume("new", "email_verification", t0.Add(25*time.Hour)), pgx.ErrNoRows, "expired")
	require.NoError(t, consume("new", "email_verification", t0.Add(time.Hour)))
	require.ErrorIs(t, consume("new", "email_verification", t0.Add(time.Hour)), pgx.ErrNoRows, "single use")

	n, err := q.DeleteOldTokens(ctx, t0.Add(2*time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
}

// Ten concurrent uses of one token: exactly one wins (spec 0003 §6).
func TestConcurrent_ConsumeTokenOnce(t *testing.T) {
	ctx := context.Background()
	q := sqlcgen.New(testdb.NewMigrated(t).AppPool)
	u := insertUser(t, q, "ana@example.com")
	require.NoError(t, q.InsertToken(ctx, sqlcgen.InsertTokenParams{ID: id.New(), UserID: u.ID, Purpose: "password_reset", TokenHash: hash("t"), ExpiresAt: t0.Add(time.Hour), Now: t0}))

	const n = 10
	var wins atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			<-start
			_, err := q.ConsumeToken(ctx, sqlcgen.ConsumeTokenParams{TokenHash: hash("t"), Purpose: "password_reset", Now: t0})
			switch {
			case err == nil:
				wins.Add(1)
			case !errors.Is(err, pgx.ErrNoRows):
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()
	require.EqualValues(t, 1, wins.Load())
}

func ptr[T any](v T) *T { return &v }
