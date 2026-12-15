// Package dbuser creates or updates the database user of the application (spec 0002): a
// login role, member of omni_app, without owner rights, so row level security applies to
// it. `omni migrate up` calls Ensure after migrating when APP_DB_PASSWORD is set (spec
// 0025), so a production install needs no psql. It does what scripts/db/create-app-user.sh
// does in development.
package dbuser

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DefaultName is the application user when APP_DB_USER is empty.
const DefaultName = "omni_api"

// MinPasswordLen is the shortest password accepted in production (config enforces it).
const MinPasswordLen = 16

var validName = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// ErrPowerfulRole means the name belongs to a superuser, a role that bypasses row level
// security, the role running the migration or an owner of objects: turning it into the
// application user would strip its powers or leave row level security off.
var ErrPowerfulRole = errors.New("dbuser: the role already exists with more rights (superuser, BYPASSRLS, owner or the migrating user); choose another APP_DB_USER")

// ErrNoAppRole means the migrations have not created omni_app yet.
var ErrNoAppRole = errors.New("dbuser: role omni_app is missing; run the migrations first")

// ensureRole creates the role or, when it exists, resets its password and attributes.
const ensureRole = `DO $$
DECLARE
  u text := current_setting('omni.app_user');
  p text := current_setting('omni.app_password');
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = u) THEN
    EXECUTE format('ALTER ROLE %I LOGIN PASSWORD %L NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE', u, p);
  ELSE
    EXECUTE format('CREATE ROLE %I LOGIN PASSWORD %L NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE', u, p);
  END IF;
END $$`

// ValidateName checks APP_DB_USER.
func ValidateName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("dbuser: APP_DB_USER %q is not a valid role name (lowercase letters, digits and _)", name)
	}
	return nil
}

// Ensure creates the login role name with password, or updates its password, and grants
// it omni_app. owner connects as the owner of the tables. Idempotent. The password never
// appears in errors or statement texts; everything runs in one transaction.
func Ensure(ctx context.Context, owner *pgxpool.Pool, name, password string) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	if password == "" {
		return errors.New("dbuser: APP_DB_PASSWORD is empty")
	}
	return pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		var hasApp bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'omni_app')`).Scan(&hasApp); err != nil {
			return fmt.Errorf("dbuser: look up omni_app: %w", err)
		}
		if !hasApp {
			return ErrNoAppRole
		}
		var powerful bool
		err := tx.QueryRow(ctx, `
SELECT r.rolsuper OR r.rolbypassrls OR r.rolname = current_user
       OR EXISTS (SELECT 1 FROM pg_class c WHERE c.relowner = r.oid)
       OR EXISTS (SELECT 1 FROM pg_namespace n WHERE n.nspowner = r.oid)
  FROM pg_roles r WHERE r.rolname = $1`, name).Scan(&powerful)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("dbuser: look up role: %w", err)
		}
		if powerful {
			return ErrPowerfulRole
		}
		// The password reaches PostgreSQL only as a bound parameter, kept in a setting local to
		// this transaction; the DO block builds the statement server side. So the password is
		// never in a statement text that tracing, pg_stat_statements or the server log record.
		if _, err := tx.Exec(ctx, `SELECT set_config('omni.app_user', $1, true), set_config('omni.app_password', $2, true)`, name, password); err != nil {
			return fmt.Errorf("dbuser: set parameters: %w", err)
		}
		if _, err := tx.Exec(ctx, ensureRole); err != nil {
			// The error context can quote the built statement, which holds the password.
			return fmt.Errorf("dbuser: create or alter role %s failed", name)
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('omni.app_password', '', true)`); err != nil {
			return fmt.Errorf("dbuser: clear parameters: %w", err)
		}
		var member bool
		if err := tx.QueryRow(ctx, `SELECT pg_has_role($1, 'omni_app', 'MEMBER')`, name).Scan(&member); err != nil {
			return fmt.Errorf("dbuser: check membership: %w", err)
		}
		if !member {
			if _, err := tx.Exec(ctx, "GRANT omni_app TO "+pgx.Identifier{name}.Sanitize()); err != nil {
				return fmt.Errorf("dbuser: grant omni_app: %w", err)
			}
		}
		return nil
	})
}
