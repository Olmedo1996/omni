//go:build integration

package tx_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

// rlsViolations lists every object of schema public that would let a query skip row
// level security (spec 0002 §5):
//   - a table with a tenant_id column without ENABLE and FORCE ROW LEVEL SECURITY;
//   - such a table without a policy that uses app.tenant_id in USING and WITH CHECK,
//     or with a policy whose USING or WITH CHECK does not use it (permissive policies
//     are OR-ed, so one loose policy opens the table). The only exception (ADR-0037):
//     in the tables of userScopedTables, a FOR SELECT policy without WITH CHECK whose
//     USING uses app.user_id (read-only, per user);
//   - a view without security_invoker = true (it would run with the owner's rights);
//   - a SECURITY DEFINER function (same reason). Extension functions are ignored.
func rlsViolations(ctx context.Context, t *testing.T, pool *pgxpool.Pool, extraUserScoped ...string) []string {
	t.Helper()
	userScoped := append(append([]string{}, userScopedTables...), extraUserScoped...)
	rows, err := pool.Query(ctx, `
WITH tenant_tables AS (
  SELECT c.oid, c.relname, c.relrowsecurity, c.relforcerowsecurity
  FROM pg_class c
  JOIN pg_namespace n ON n.oid = c.relnamespace
  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
  WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
)
SELECT 'table ' || relname || ': ROW LEVEL SECURITY not enabled'
  FROM tenant_tables WHERE NOT relrowsecurity
UNION ALL
SELECT 'table ' || relname || ': ROW LEVEL SECURITY not forced'
  FROM tenant_tables WHERE NOT relforcerowsecurity
UNION ALL
SELECT 'table ' || tt.relname || ': no policy uses app.tenant_id in USING and WITH CHECK'
  FROM tenant_tables tt
  WHERE NOT EXISTS (
    SELECT 1 FROM pg_policies p
    WHERE p.schemaname = 'public' AND p.tablename = tt.relname
      AND p.qual LIKE '%app.tenant_id%' AND p.with_check LIKE '%app.tenant_id%')
UNION ALL
SELECT 'table ' || p.tablename || ': policy ' || p.policyname || ' does not use app.tenant_id'
  FROM pg_policies p
  JOIN tenant_tables tt ON tt.relname = p.tablename
  WHERE p.schemaname = 'public'
    AND (coalesce(p.qual, '') NOT LIKE '%app.tenant_id%'
         OR (p.with_check IS NOT NULL AND p.with_check NOT LIKE '%app.tenant_id%'))
    AND NOT (p.tablename = ANY ($1::text[]) AND p.cmd = 'SELECT' AND p.with_check IS NULL
             AND p.qual LIKE '%app.user_id%')
UNION ALL
SELECT 'view ' || c.relname || ': without security_invoker = true'
  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
  WHERE n.nspname = 'public' AND c.relkind IN ('v', 'm')
    AND NOT coalesce('security_invoker=true' = ANY (c.reloptions), false)
UNION ALL
SELECT 'function ' || p.proname || ': SECURITY DEFINER'
  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
  WHERE n.nspname = 'public' AND p.prosecdef
    AND NOT EXISTS (SELECT 1 FROM pg_depend d
                    WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
ORDER BY 1`, userScoped)
	require.NoError(t, err)
	var out []string
	for rows.Next() {
		var v string
		require.NoError(t, rows.Scan(&v))
		out = append(out, v)
	}
	require.NoError(t, rows.Err())
	return out
}

// userScopedTables may have, besides the tenant policy, a read-only policy per user
// (ADR-0037): memberships, to list "my companies" without an active company.
var userScopedTables = []string{"memberships"}

// Acceptance criterion 2: every migration of every later spec must keep this test green.
// A new table with tenant_id but without forced RLS fails here, naming the table.
func TestSchema_TenantTablesHaveForcedRLS(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	require.Empty(t, rlsViolations(ctx, t, d.Pool), "fix the migration: see the RLS template in .claude/skills/db-migration")

	// The check checks itself: bad objects are reported by name.
	t.Run("detects bad objects", func(t *testing.T) {
		_, err := d.Pool.Exec(ctx, `
			CREATE TABLE bad_no_rls (id uuid PRIMARY KEY, tenant_id uuid NOT NULL);
			CREATE TABLE bad_not_forced (id uuid PRIMARY KEY, tenant_id uuid NOT NULL);
			ALTER TABLE bad_not_forced ENABLE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON bad_not_forced
			  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
			  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
			CREATE TABLE bad_loose_policy (id uuid PRIMARY KEY, tenant_id uuid NOT NULL);
			ALTER TABLE bad_loose_policy ENABLE ROW LEVEL SECURITY;
			ALTER TABLE bad_loose_policy FORCE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON bad_loose_policy
			  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
			  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
			CREATE POLICY everyone ON bad_loose_policy USING (true);
			CREATE VIEW bad_view AS SELECT id FROM bad_no_rls;
			CREATE FUNCTION bad_definer() RETURNS int LANGUAGE sql SECURITY DEFINER AS 'SELECT 1';
			CREATE TABLE user_scoped_ok (tenant_id uuid NOT NULL, user_id uuid NOT NULL);
			ALTER TABLE user_scoped_ok ENABLE ROW LEVEL SECURITY;
			ALTER TABLE user_scoped_ok FORCE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON user_scoped_ok
			  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
			  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
			CREATE POLICY read_own ON user_scoped_ok FOR SELECT
			  USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid);
			CREATE TABLE user_scoped_all (tenant_id uuid NOT NULL, user_id uuid NOT NULL);
			ALTER TABLE user_scoped_all ENABLE ROW LEVEL SECURITY;
			ALTER TABLE user_scoped_all FORCE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON user_scoped_all
			  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
			  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
			CREATE POLICY all_own ON user_scoped_all
			  USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid);
			CREATE TABLE user_scoped_no_tenant (tenant_id uuid NOT NULL, user_id uuid NOT NULL);
			ALTER TABLE user_scoped_no_tenant ENABLE ROW LEVEL SECURITY;
			ALTER TABLE user_scoped_no_tenant FORCE ROW LEVEL SECURITY;
			CREATE POLICY read_own ON user_scoped_no_tenant FOR SELECT
			  USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid);
			CREATE TABLE not_user_scoped (tenant_id uuid NOT NULL, user_id uuid NOT NULL);
			ALTER TABLE not_user_scoped ENABLE ROW LEVEL SECURITY;
			ALTER TABLE not_user_scoped FORCE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON not_user_scoped
			  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
			  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
			CREATE POLICY read_own ON not_user_scoped FOR SELECT
			  USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid);`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = d.Pool.Exec(ctx, `DROP VIEW bad_view; DROP TABLE bad_no_rls, bad_not_forced, bad_loose_policy,
				user_scoped_ok, user_scoped_all, user_scoped_no_tenant, not_user_scoped; DROP FUNCTION bad_definer();`)
		})

		// Fact checked here (plan 0004 §2): a FOR SELECT policy has no WITH CHECK.
		var withCheck *string
		require.NoError(t, d.Pool.QueryRow(ctx, `SELECT with_check FROM pg_policies
			WHERE tablename = 'user_scoped_ok' AND policyname = 'read_own'`).Scan(&withCheck))
		require.Nil(t, withCheck)

		require.Equal(t, []string{
			"function bad_definer: SECURITY DEFINER",
			"table bad_loose_policy: policy everyone does not use app.tenant_id",
			"table bad_no_rls: ROW LEVEL SECURITY not enabled",
			"table bad_no_rls: ROW LEVEL SECURITY not forced",
			"table bad_no_rls: no policy uses app.tenant_id in USING and WITH CHECK",
			"table bad_not_forced: ROW LEVEL SECURITY not forced",
			"table not_user_scoped: policy read_own does not use app.tenant_id",
			"table user_scoped_all: policy all_own does not use app.tenant_id",
			"table user_scoped_no_tenant: no policy uses app.tenant_id in USING and WITH CHECK",
			"view bad_view: without security_invoker = true",
		}, rlsViolations(ctx, t, d.Pool, "user_scoped_ok", "user_scoped_all", "user_scoped_no_tenant"))
	})
}
