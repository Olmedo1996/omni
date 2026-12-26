//go:build integration

package tx_test

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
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
// (ADR-0037): memberships, to list "my companies" without an active company;
// tenant_auth_settings, so the login asks whether any company of the person requires
// two-step sign-in before any company is active (spec 0036); custom_roles, so "my companies"
// carries the permissions of the person's custom role (spec 0056).
var userScopedTables = []string{"memberships", "tenant_auth_settings", "custom_roles"}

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

// globalTables are the tables of schema public without tenant_id, each with the reason
// why its rows do not belong to one company (spec 0005 §5.4). A new table without
// tenant_id fails until it is added here on purpose.
var globalTables = map[string]string{
	"users":                 "a person can belong to several companies",
	"auth_identities":       "how a person proves who they are, not a company's data",
	"sessions":              "belong to a person; the active company is a mutable attribute",
	"auth_tokens":           "one-use tokens of a person (verification, password reset)",
	"tenants":               "the companies themselves: the id of the row is the tenant",
	"installation":          "single row about the whole installation (first-admin setup)",
	"user_mfa":              "a person's two-step sign-in, one for all their companies (spec 0036)",
	"user_mfa_backup_codes": "backup codes of a person's two-step sign-in (spec 0036)",
	"mfa_challenges":        "second step of a login, before any company is active (spec 0036)",
	"trusted_devices":       "browsers a person chose to remember after the second step, one for all their companies (spec 0046)",
	"user_passkeys":         "a person's passkeys, one set for all their companies (spec 0046)",
	"webauthn_challenges":   "passkey ceremonies in progress, before any company is active (spec 0046)",
	"sso_domain_routes":     "verified email domain to its company, read at sign-in before any company is known (spec 0022)",
	"help_center_addresses": "public address of a help center to its company, read before any company is known (spec 0049)",
	"attachment_deletions":  "S3 keys of deleted files, swept without a company so a deleted company's files go too; the key names its company (spec 0029)",
	"ops_status":            "what backup.sh reports about the whole installation (spec 0047)",
	"ops_alerts":            "state of the operator checks of the installation, no company data (spec 0047)",
	"goose_db_version":      "applied migrations",
	"river_job":             "job queue of the installation; the company travels in metadata and args",
	"river_leader":          "River internals: leader election",
	"river_migration":       "River internals: applied migrations",
	"river_notification":    "River internals: notifications between clients",
	"river_queue":           "River internals: queue state",
}

// tenantSchemaViolations lists:
//   - a table without tenant_id that is not in globals;
//   - an entry of globals whose table does not exist (or has tenant_id);
//   - a foreign key between two tables with tenant_id that does not match one tenant_id
//     with the other, so the database could link rows of two companies.
func tenantSchemaViolations(ctx context.Context, t *testing.T, pool *pgxpool.Pool, globals map[string]string) []string {
	t.Helper()
	rows, err := pool.Query(ctx, `
WITH tables AS (
  SELECT c.oid, c.relname, a.attnum AS tenant_attnum
  FROM pg_class c
  JOIN pg_namespace n ON n.oid = c.relnamespace
  LEFT JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
  WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
)
SELECT 'table ' || relname || ': no tenant_id and not in globalTables'
  FROM tables WHERE tenant_attnum IS NULL AND NOT relname = ANY ($1::text[])
UNION ALL
SELECT 'globalTables entry ' || g.name || ': no such table without tenant_id'
  FROM unnest($1::text[]) AS g(name)
  WHERE NOT EXISTS (SELECT 1 FROM tables WHERE relname = g.name AND tenant_attnum IS NULL)
UNION ALL
SELECT 'table ' || own.relname || ': foreign key ' || fk.conname || ' to ' || ref.relname || ' does not include tenant_id'
  FROM pg_constraint fk
  JOIN tables own ON own.oid = fk.conrelid AND own.tenant_attnum IS NOT NULL
  JOIN tables ref ON ref.oid = fk.confrelid AND ref.tenant_attnum IS NOT NULL
  WHERE fk.contype = 'f'
    AND NOT EXISTS (SELECT 1 FROM unnest(fk.conkey, fk.confkey) AS k(own_col, ref_col)
                    WHERE k.own_col = own.tenant_attnum AND k.ref_col = ref.tenant_attnum)
ORDER BY 1`, slices.Collect(maps.Keys(globals)))
	require.NoError(t, err)
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	if len(out) == 0 {
		return nil
	}
	return out
}

func TestSchema_GlobalTablesAreListedAndForeignKeysKeepTheTenant(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	require.Empty(t, tenantSchemaViolations(ctx, t, d.Pool, globalTables),
		"give the table a tenant_id (or list it in globalTables with its reason), and include tenant_id in the foreign key")
	for table, reason := range globalTables {
		require.NotEmpty(t, reason, "globalTables[%q] needs a reason", table)
	}

	// The check checks itself.
	_, err := d.Pool.Exec(ctx, `
		CREATE TABLE bad_global (id uuid PRIMARY KEY);
		CREATE TABLE fk_parent (id uuid PRIMARY KEY, tenant_id uuid NOT NULL,
		  UNIQUE (tenant_id, id), UNIQUE (id, tenant_id));
		CREATE TABLE fk_good (tenant_id uuid NOT NULL, parent_id uuid,
		  CONSTRAINT good_fk FOREIGN KEY (tenant_id, parent_id) REFERENCES fk_parent (tenant_id, id));
		CREATE TABLE fk_bad (tenant_id uuid NOT NULL, parent_id uuid,
		  CONSTRAINT bad_fk FOREIGN KEY (parent_id) REFERENCES fk_parent (id));
		CREATE TABLE fk_crossed (tenant_id uuid NOT NULL, parent_id uuid,
		  CONSTRAINT crossed_fk FOREIGN KEY (tenant_id, parent_id) REFERENCES fk_parent (id, tenant_id));`)
	require.NoError(t, err)
	stale := maps.Clone(globalTables)
	stale["gone_table"] = "removed by a later migration"

	require.Equal(t, []string{
		"globalTables entry gone_table: no such table without tenant_id",
		"table bad_global: no tenant_id and not in globalTables",
		"table fk_bad: foreign key bad_fk to fk_parent does not include tenant_id",
		"table fk_crossed: foreign key crossed_fk to fk_parent does not include tenant_id",
	}, tenantSchemaViolations(ctx, t, d.Pool, stale))
}
