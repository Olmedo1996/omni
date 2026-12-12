//go:build integration

package isolation_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
	"github.com/Olmedo1996/omni/tests/isolation"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// insufficientPrivilege is the code of a missing GRANT and of a row rejected by row level
// security.
const insufficientPrivilege = "42501"

// foreignKeyViolation is the code of a delete or update that a foreign key forbids.
const foreignKeyViolation = "23503"

// errRollback undoes the transaction of an attack, whatever it did.
var errRollback = errors.New("rollback")

// tableViolations attacks one table as the application user with company a set, and
// returns what a could do to the rows of b. Each statement has its own transaction (an
// error aborts it) and is rolled back.
func tableViolations(t *testing.T, w *isolation.World, table string, a, b uuid.UUID) []string {
	t.Helper()
	ctx := ptenancy.WithTenantID(context.Background(), a)
	runner := tx.NewRunner(w.Env.DB.AppPool, testkit.Discard)
	name := pgx.Identifier{table}.Sanitize()
	var out []string
	report := func(format string, args ...any) {
		out = append(out, table+": "+fmt.Sprintf(format, args...))
	}

	// Without rows of both companies the attacks would prove nothing.
	var row string
	for company, id := range map[string]uuid.UUID{"A": a, "B": b} {
		if w.Env.Count(`SELECT count(*) FROM `+name+` WHERE tenant_id = $1`, id) == 0 {
			report("no rows of %s: seed it in the registry file of its module", company)
		}
	}
	if len(out) > 0 {
		return out
	}
	require.NoError(t, w.Env.DB.Pool.QueryRow(context.Background(),
		`SELECT to_jsonb(x)::text FROM `+name+` x WHERE tenant_id = $1 LIMIT 1`, b).Scan(&row))

	// attack returns the rows affected by one statement and the SQLSTATE if it failed.
	attack := func(query bool, sql string, args ...any) (n int64, code string) {
		err := runner.WithTenant(ctx, func(ctx context.Context) error {
			q, err := tx.From(ctx)
			if err != nil {
				return err
			}
			if query {
				if err := q.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
					return err
				}
			} else {
				tag, err := q.Exec(ctx, sql, args...)
				if err != nil {
					return err
				}
				n = tag.RowsAffected()
			}
			return errRollback
		})
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			return 0, pg.Code
		}
		require.ErrorIs(t, err, errRollback, "%s: %s", table, sql)
		return n, ""
	}

	// Control: the company set does see its rows (a broken setting would hide everything).
	if n, code := attack(true, `SELECT count(*) FROM `+name+` WHERE tenant_id = $1`, a); n == 0 {
		report("A cannot read its own rows (%s)", code)
	}
	if n, code := attack(true, `SELECT count(*) FROM `+name+` WHERE tenant_id = $1`, b); n != 0 || code != "" {
		report("A reads %d rows of B (%s)", n, code)
	}
	for verb, sql := range map[string]string{
		"updates": `UPDATE ` + name + ` SET tenant_id = tenant_id WHERE tenant_id = $1`,
		"deletes": `DELETE FROM ` + name + ` WHERE tenant_id = $1`,
	} {
		if n, code := attack(false, sql, b); n != 0 || (code != "" && code != insufficientPrivilege) {
			report("A %s %d rows of B (%s)", verb, n, code)
		}
	}
	// PostgreSQL checks row level security before the unique constraints, so a copy of a
	// row of B is rejected for being of B and not for being a duplicate.
	insert := `INSERT INTO ` + name + ` SELECT * FROM jsonb_populate_record(NULL::` + name + `, $1::jsonb)`
	if _, code := attack(false, insert, row); code != insufficientPrivilege {
		report("inserting a row of B is not rejected by row level security (%q)", code)
	}
	if _, code := attack(false, `UPDATE `+name+` SET tenant_id = $1 WHERE tenant_id = $2`, b, a); code != insufficientPrivilege {
		report("moving a row of A to B is not rejected by row level security (%q)", code)
	}
	// Without WHERE the read policy does not apply, so these reach whatever the write
	// policies allow: exactly the rows of A. A foreign key that protects the rows of A
	// (a connection with an inbox) also fails closed: PostgreSQL stops at the first row it
	// may not delete, and the filtered attacks above already showed the rows of B cannot
	// be reached. Any other error is reported.
	own := int64(w.Env.Count(`SELECT count(*) FROM `+name+` WHERE tenant_id = $1`, a))
	for verb, sql := range map[string]string{
		"a DELETE":  `DELETE FROM ` + name,
		"an UPDATE": `UPDATE ` + name + ` SET tenant_id = '` + a.String() + `'`,
	} {
		if n, code := attack(false, sql); code != insufficientPrivilege && code != foreignKeyViolation && (code != "" || n != own) {
			report("%s without WHERE reaches %d rows and A has %d (%s)", verb, n, own, code)
		}
	}
	slices.Sort(out)
	return out
}

// Acceptance criterion 7: in every table with tenant_id, A cannot read, change, delete or
// create rows of B (spec 0005 §5.4).
func TestTenantTables(t *testing.T) {
	w := newWorld(t)
	for _, table := range w.TenantTables() {
		t.Run(table, func(t *testing.T) {
			defer w.On(t)()
			require.Empty(t, tableViolations(t, w, table, w.A.ID, w.B.ID))
		})
	}

	// The check checks itself: a table without rows and a table without isolation.
	t.Run("detects bad tables", func(t *testing.T) {
		defer w.On(t)()
		w.Env.Exec(`CREATE TABLE bad_empty (id uuid PRIMARY KEY, tenant_id uuid NOT NULL)`)
		w.Env.Exec(`CREATE TABLE bad_open (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id uuid NOT NULL)`)
		w.Env.Exec(`GRANT SELECT, INSERT, UPDATE, DELETE ON bad_empty, bad_open TO omni_app`)
		w.Env.Exec(`INSERT INTO bad_open (tenant_id) VALUES ($1), ($2)`, w.A.ID, w.B.ID)

		// Reads are isolated but writes are not: only a statement without WHERE shows it,
		// because a WHERE on tenant_id also applies the read policy.
		w.Env.Exec(`
			CREATE TABLE bad_write (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id uuid NOT NULL);
			ALTER TABLE bad_write ENABLE ROW LEVEL SECURITY;
			ALTER TABLE bad_write FORCE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON bad_write
			  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
			  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
			CREATE POLICY loose_delete ON bad_write FOR DELETE USING (true);
			CREATE POLICY loose_update ON bad_write FOR UPDATE USING (true);
			GRANT SELECT, INSERT, UPDATE, DELETE ON bad_write TO omni_app`)
		w.Env.Exec(`INSERT INTO bad_write (tenant_id) VALUES ($1), ($2)`, w.A.ID, w.B.ID)

		require.Equal(t, []string{
			"bad_write: a DELETE without WHERE reaches 2 rows and A has 1 ()",
			"bad_write: an UPDATE without WHERE reaches 2 rows and A has 1 ()",
		}, tableViolations(t, w, "bad_write", w.A.ID, w.B.ID))
		require.Equal(t, []string{
			"bad_empty: no rows of A: seed it in the registry file of its module",
			"bad_empty: no rows of B: seed it in the registry file of its module",
		}, sorted(tableViolations(t, w, "bad_empty", w.A.ID, w.B.ID)))
		require.Equal(t, []string{
			"bad_open: A deletes 1 rows of B ()",
			"bad_open: A reads 1 rows of B ()",
			"bad_open: A updates 1 rows of B ()",
			"bad_open: a DELETE without WHERE reaches 2 rows and A has 1 ()",
			"bad_open: an UPDATE without WHERE reaches 2 rows and A has 1 ()",
			`bad_open: inserting a row of B is not rejected by row level security ("23505")`,
			`bad_open: moving a row of A to B is not rejected by row level security ("")`,
		}, tableViolations(t, w, "bad_open", w.A.ID, w.B.ID))
	})
}

func sorted(s []string) []string {
	slices.Sort(s)
	return s
}
