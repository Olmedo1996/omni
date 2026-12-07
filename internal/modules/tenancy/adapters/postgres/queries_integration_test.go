//go:build integration

package postgres_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// These tests run the spec 0004 queries as the application user, through tx, so row
// level security applies.

var (
	t0      = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	discard = slog.New(slog.NewTextHandler(io.Discard, nil))
)

type env struct {
	d *testdb.DB
	r *tx.Runner
}

func newEnv(t *testing.T) env {
	t.Helper()
	d := testdb.NewMigrated(t)
	return env{d: d, r: tx.NewRunner(d.AppPool, discard)}
}

func (e env) user(t *testing.T, email string) uuid.UUID {
	t.Helper()
	u := id.New()
	_, err := e.d.Pool.Exec(context.Background(), `INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'X')`, u, email)
	require.NoError(t, err)
	return u
}

func q(ctx context.Context, t *testing.T) *sqlcgen.Queries {
	t.Helper()
	db, err := tx.From(ctx)
	require.NoError(t, err)
	return sqlcgen.New(db)
}

// company creates a company with admin as its admin, like the create use case does.
func (e env) company(t *testing.T, name string, admin uuid.UUID) uuid.UUID {
	t.Helper()
	tid := id.New()
	require.NoError(t, e.r.WithTenant(tenancy.WithTenantID(context.Background(), tid), func(ctx context.Context) error {
		require.NoError(t, q(ctx, t).InsertTenant(ctx, sqlcgen.InsertTenantParams{
			ID: tid, Name: name, DefaultLocale: "es", TimeZone: "UTC", CreatedBy: &admin, Now: t0,
		}))
		n, err := q(ctx, t).InsertMembership(ctx, sqlcgen.InsertMembershipParams{TenantID: tid, UserID: admin, Role: "admin", Now: t0})
		require.EqualValues(t, 1, n)
		return err
	}))
	return tid
}

func TestQueries_InstallationRowStartsNotConfigured(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	require.NoError(t, e.r.WithoutTenant(ctx, "test.setup", func(ctx context.Context) error {
		done, err := q(ctx, t).GetInstallation(ctx)
		require.NoError(t, err)
		require.Nil(t, done)
		n, err := q(ctx, t).CompleteSetup(ctx, t0)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
		n, err = q(ctx, t).CompleteSetup(ctx, t0)
		require.NoError(t, err)
		require.Zero(t, n, "only once")
		return q(ctx, t).MarkSetupDone(ctx, t0)
	}))
}

// ADR-0037: inside ForUser a user lists their memberships of every company, never another
// person's, and cannot write.
func TestQueries_ForUserReadsOnlyOwnMembershipsAndCannotWrite(t *testing.T) {
	e := newEnv(t)
	ana, bea := e.user(t, "ana@example.com"), e.user(t, "bea@example.com")
	a := e.company(t, "A", ana)
	b := e.company(t, "B", bea)
	require.NoError(t, e.r.WithTenant(tenancy.WithTenantID(context.Background(), b), func(ctx context.Context) error {
		_, err := q(ctx, t).InsertMembership(ctx, sqlcgen.InsertMembershipParams{TenantID: b, UserID: ana, Role: "agent", Now: t0})
		return err
	}))

	ctx := auth.WithPrincipal(context.Background(), auth.Principal{UserID: ana})
	require.NoError(t, e.r.ForUser(ctx, "test.mine", func(ctx context.Context) error {
		mine, err := q(ctx, t).ListMyMemberships(ctx, ana)
		require.NoError(t, err)
		require.Len(t, mine, 2)
		// Even asking for Bea's rows, RLS shows none.
		theirs, err := q(ctx, t).ListMyMemberships(ctx, bea)
		require.NoError(t, err)
		require.Empty(t, theirs)
		_, err = q(ctx, t).GetMyMembership(ctx, sqlcgen.GetMyMembershipParams{UserID: ana, TenantID: a})
		require.NoError(t, err)
		_, err = q(ctx, t).GetMembership(ctx, sqlcgen.GetMembershipParams{TenantID: b, UserID: bea})
		require.ErrorIs(t, err, pgx.ErrNoRows)
		return nil
	}))

	// Writes: the per-user policy is FOR SELECT only. UPDATE and DELETE see no row;
	// INSERT fails the tenant policy's WITH CHECK.
	require.NoError(t, e.r.ForUser(ctx, "test.write", func(ctx context.Context) error {
		n, err := q(ctx, t).UpdateRole(ctx, sqlcgen.UpdateRoleParams{TenantID: b, UserID: ana, Role: "admin", Now: t0})
		require.NoError(t, err)
		require.Zero(t, n)
		n, err = q(ctx, t).DeleteMembership(ctx, sqlcgen.DeleteMembershipParams{TenantID: a, UserID: ana})
		require.NoError(t, err)
		require.Zero(t, n)
		return nil
	}))
	err := e.r.ForUser(ctx, "test.insert", func(ctx context.Context) error {
		_, err := q(ctx, t).InsertMembership(ctx, sqlcgen.InsertMembershipParams{TenantID: b, UserID: ana, Role: "admin", Now: t0})
		return err
	})
	require.ErrorContains(t, err, "row-level security")
}

func TestQueries_InvitationOpenUniqueAndConsumeOnce(t *testing.T) {
	e := newEnv(t)
	ana := e.user(t, "ana@example.com")
	a := e.company(t, "A", ana)
	ctx := tenancy.WithTenantID(context.Background(), a)
	inv := id.New()
	require.NoError(t, e.r.WithTenant(ctx, func(ctx context.Context) error {
		p := sqlcgen.InsertInvitationParams{ID: inv, TenantID: a, Email: "Eva@example.com", Role: "agent", InvitedBy: &ana, ExpiresAt: t0.Add(time.Hour), Now: t0}
		n, err := q(ctx, t).InsertInvitation(ctx, p)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
		p.ID, p.Email = id.New(), "eva@EXAMPLE.com"
		n, err = q(ctx, t).InsertInvitation(ctx, p)
		require.NoError(t, err)
		require.Zero(t, n, "one open invitation per email, case-insensitive")

		n, err = q(ctx, t).SetInvitationToken(ctx, sqlcgen.SetInvitationTokenParams{TenantID: a, ID: inv, TokenHash: []byte("h1"), Now: t0})
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
		got, err := q(ctx, t).ConsumeInvitation(ctx, sqlcgen.ConsumeInvitationParams{TenantID: a, TokenHash: []byte("h1"), AcceptedBy: &ana, Now: t0})
		require.NoError(t, err)
		require.Equal(t, inv, got.ID)
		_, err = q(ctx, t).ConsumeInvitation(ctx, sqlcgen.ConsumeInvitationParams{TenantID: a, TokenHash: []byte("h1"), AcceptedBy: &ana, Now: t0})
		require.ErrorIs(t, err, pgx.ErrNoRows, "one use")
		n, err = q(ctx, t).RevokeInvitation(ctx, sqlcgen.RevokeInvitationParams{TenantID: a, ID: inv, Now: t0})
		require.NoError(t, err)
		require.Zero(t, n, "an accepted invitation cannot be revoked")
		return nil
	}))
	// Another company sees nothing.
	b := e.company(t, "B", ana)
	require.NoError(t, e.r.WithTenant(tenancy.WithTenantID(context.Background(), b), func(ctx context.Context) error {
		_, err := q(ctx, t).GetInvitation(ctx, sqlcgen.GetInvitationParams{TenantID: a, ID: inv})
		require.ErrorIs(t, err, pgx.ErrNoRows)
		return nil
	}))
}

func TestQueries_UpdateTenantVersionAndActiveTenantCleared(t *testing.T) {
	e := newEnv(t)
	ana := e.user(t, "ana@example.com")
	a := e.company(t, "A", ana)
	ctx := tenancy.WithTenantID(context.Background(), a)
	require.NoError(t, e.r.WithTenant(ctx, func(ctx context.Context) error {
		got, err := q(ctx, t).UpdateTenant(ctx, sqlcgen.UpdateTenantParams{ID: a, Version: 1, Name: "A2", DefaultLocale: "en", TimeZone: "UTC", Now: t0})
		require.NoError(t, err)
		require.EqualValues(t, 2, got.Version)
		_, err = q(ctx, t).UpdateTenant(ctx, sqlcgen.UpdateTenantParams{ID: a, Version: 1, Name: "A3", DefaultLocale: "en", TimeZone: "UTC", Now: t0})
		require.ErrorIs(t, err, pgx.ErrNoRows, "stale version")
		_, err = q(ctx, t).LockTenant(ctx, a)
		require.NoError(t, err)
		admins, err := q(ctx, t).CountAdmins(ctx, a)
		require.NoError(t, err)
		require.EqualValues(t, 1, admins)
		return nil
	}))
	// Deleting the company clears the active company of the sessions (ON DELETE SET NULL).
	_, err := e.d.Pool.Exec(context.Background(), `INSERT INTO sessions (id, token_hash, user_id, auth_method, created_at, last_seen_at, active_tenant_id)
		VALUES ($1, 'x', $2, 'local', now(), now(), $3)`, id.New(), ana, a)
	require.NoError(t, err)
	_, err = e.d.Pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, a)
	require.NoError(t, err)
	var active *uuid.UUID
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), `SELECT active_tenant_id FROM sessions`).Scan(&active))
	require.Nil(t, active)
}
