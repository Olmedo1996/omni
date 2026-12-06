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
//     are OR-ed, so one loose policy opens the table);
//   - a view without security_invoker = true (it would run with the owner's rights);
//   - a SECURITY DEFINER function (same reason). Extension functions are ignored.
func rlsViolations(ctx context.Context, t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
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
ORDER BY 1`)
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
			CREATE FUNCTION bad_definer() RETURNS int LANGUAGE sql SECURITY DEFINER AS 'SELECT 1';`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = d.Pool.Exec(ctx, `DROP VIEW bad_view; DROP TABLE bad_no_rls, bad_not_forced, bad_loose_policy; DROP FUNCTION bad_definer();`)
		})

		require.Equal(t, []string{
			"function bad_definer: SECURITY DEFINER",
			"table bad_loose_policy: policy everyone does not use app.tenant_id",
			"table bad_no_rls: ROW LEVEL SECURITY not enabled",
			"table bad_no_rls: ROW LEVEL SECURITY not forced",
			"table bad_no_rls: no policy uses app.tenant_id in USING and WITH CHECK",
			"table bad_not_forced: ROW LEVEL SECURITY not forced",
			"view bad_view: without security_invoker = true",
		}, rlsViolations(ctx, t, d.Pool))
	})
}
