-- Spec 0002: application role. The application connects with a LOGIN user that is a
-- member of omni_app: it owns nothing, is not a superuser and has no BYPASSRLS, so row
-- level security applies to it (an owner would skip RLS). Migrations keep running as the
-- owner of the tables. The LOGIN user is created by the operator (scripts/db/create-app-user.sh
-- in development and CI): no password lives in a migration.
--
-- Roles are global to the PostgreSQL cluster: two databases on the same server (omni and
-- omni_test) share omni_app, hence IF NOT EXISTS.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'omni_app') THEN
        CREATE ROLE omni_app NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
    END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA public TO omni_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO omni_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO omni_app;
-- Without FOR ROLE these apply to the role running the migration (the owner): they cover
-- the River tables and every future table.
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO omni_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO omni_app;
-- The application never touches the migration bookkeeping.
REVOKE ALL ON goose_db_version FROM omni_app;
-- Its id sequence too (looked up: the name depends on the goose version).
-- +goose StatementBegin
DO $$
DECLARE
    seq text := pg_get_serial_sequence('goose_db_version', 'id');
BEGIN
    IF seq IS NOT NULL THEN
        EXECUTE format('REVOKE ALL ON SEQUENCE %s FROM omni_app', seq);
    END IF;
END
$$;
-- +goose StatementEnd
-- Nobody but the owner creates objects in public (already the default since PostgreSQL 15).
REVOKE CREATE ON SCHEMA public FROM PUBLIC;

-- +goose Down
-- DROP ROLE fails while omni_app still has privileges in another database of the same
-- cluster: revoke them there first. Never run this in production.
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM omni_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE USAGE, SELECT ON SEQUENCES FROM omni_app;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM omni_app;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM omni_app;
REVOKE USAGE ON SCHEMA public FROM omni_app;
DROP ROLE IF EXISTS omni_app;
