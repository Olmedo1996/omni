//go:build integration

package tx_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

// The application user cannot skip row level security: it owns no table, is not a
// superuser, has no BYPASSRLS and cannot run DDL (spec 0002 §5, acceptance criterion 3).
func TestAppUser_HasNoOwnerPrivileges(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)

	var owned int
	require.NoError(t, d.Pool.QueryRow(ctx,
		`SELECT count(*) FROM pg_class c JOIN pg_roles r ON r.oid = c.relowner
		 WHERE r.rolname IN ($1, 'omni_app')`, testdb.AppUser).Scan(&owned))
	require.Zero(t, owned, "the application user owns no relation")

	var super, bypass, createRole, createDB bool
	require.NoError(t, d.Pool.QueryRow(ctx,
		`SELECT rolsuper, rolbypassrls, rolcreaterole, rolcreatedb FROM pg_roles WHERE rolname = $1`,
		testdb.AppUser).Scan(&super, &bypass, &createRole, &createDB))
	require.False(t, super)
	require.False(t, bypass)
	require.False(t, createRole)
	require.False(t, createDB)

	var isMember bool
	require.NoError(t, d.AppPool.QueryRow(ctx, `SELECT pg_has_role(current_user, 'omni_app', 'MEMBER')`).Scan(&isMember))
	require.True(t, isMember)

	_, err := d.AppPool.Exec(ctx, `CREATE TABLE app_user_must_not_create ()`)
	requirePGCode(t, err, "42501") // insufficient_privilege

	// Migration bookkeeping (goose and River) is the owner's alone.
	for _, q := range []string{
		`SELECT * FROM goose_db_version`,
		`SELECT nextval('goose_db_version_id_seq')`,
		`SELECT * FROM river_migration`,
		`DELETE FROM river_migration`,
	} {
		_, err = d.AppPool.Exec(ctx, q)
		requirePGCode(t, err, "42501")
	}
}

// The application user can use the existing tables (users is global, without RLS).
func TestAppUser_CanUseTables(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	_, err := d.AppPool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES (gen_random_uuid(), 'a@example.com', 'A')`)
	require.NoError(t, err)
	_, err = d.AppPool.Exec(ctx, `UPDATE users SET display_name = 'B'`)
	require.NoError(t, err)
	_, err = d.AppPool.Exec(ctx, `DELETE FROM users`)
	require.NoError(t, err)
}

func requirePGCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr), "want PostgreSQL error %s, got %v", code, err)
	require.Equal(t, code, pgErr.Code)
}
