//go:build integration

package dbuser_test

import (
	"context"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/dbuser"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

// userURL is d.URL with another user and password.
func userURL(t *testing.T, base, user, password string) string {
	t.Helper()
	u, err := url.Parse(base)
	require.NoError(t, err)
	u.User = url.UserPassword(user, password)
	return u.String()
}

func connectAs(t *testing.T, d *testdb.DB, user, password string) error {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), userURL(t, d.URL, user, password))
	if err != nil {
		return err
	}
	return conn.Close(context.Background())
}

func TestEnsure_CreatesUpdatesAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)

	require.NoError(t, dbuser.Ensure(ctx, d.Pool, "omni_api_prod", "first-password-123456"))
	require.NoError(t, connectAs(t, d, "omni_api_prod", "first-password-123456"))

	var super, bypass, member, owns bool
	require.NoError(t, d.Pool.QueryRow(ctx, `
SELECT r.rolsuper, r.rolbypassrls, pg_has_role(r.oid, 'omni_app', 'MEMBER'),
       EXISTS (SELECT 1 FROM pg_class c WHERE c.relowner = r.oid)
  FROM pg_roles r WHERE r.rolname = 'omni_api_prod'`).Scan(&super, &bypass, &member, &owns))
	require.False(t, super)
	require.False(t, bypass)
	require.True(t, member, "member of omni_app")
	require.False(t, owns, "owns nothing, so row level security applies")

	// Again with the same password: nothing changes and nothing fails.
	require.NoError(t, dbuser.Ensure(ctx, d.Pool, "omni_api_prod", "first-password-123456"))
	// A new password replaces the old one.
	require.NoError(t, dbuser.Ensure(ctx, d.Pool, "omni_api_prod", "second-password-123456"))
	require.NoError(t, connectAs(t, d, "omni_api_prod", "second-password-123456"))
	require.Error(t, connectAs(t, d, "omni_api_prod", "first-password-123456"))

	// The setting that carried the password does not outlive the transaction.
	var leftover string
	require.NoError(t, d.Pool.QueryRow(ctx, `SELECT coalesce(current_setting('omni.app_password', true), '')`).Scan(&leftover))
	require.Empty(t, leftover)
}

func TestEnsure_RefusesPowerfulRolesAndBadInput(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)

	var current string
	require.NoError(t, d.Pool.QueryRow(ctx, `SELECT current_user`).Scan(&current))
	require.ErrorIs(t, dbuser.Ensure(ctx, d.Pool, current, "some-password-123456"), dbuser.ErrPowerfulRole)

	_, err := d.Pool.Exec(ctx, `CREATE ROLE omni_bypass LOGIN BYPASSRLS`)
	require.NoError(t, err)
	require.ErrorIs(t, dbuser.Ensure(ctx, d.Pool, "omni_bypass", "some-password-123456"), dbuser.ErrPowerfulRole)

	require.Error(t, dbuser.Ensure(ctx, d.Pool, "omni_api_prod", ""))

	require.Error(t, dbuser.Ensure(ctx, d.Pool, "Bad-Name", "some-password-123456"))
}

func TestEnsure_NeedsMigrations(t *testing.T) {
	d := testdb.New(t)
	require.ErrorIs(t, dbuser.Ensure(context.Background(), d.Pool, "omni_api_prod", "some-password-123456"), dbuser.ErrNoAppRole)
}
