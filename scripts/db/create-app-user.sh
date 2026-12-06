#!/usr/bin/env bash
# Crea (o actualiza) el usuario de BD de la aplicación y lo hace miembro de omni_app (spec 0002).
# Idempotente: se puede ejecutar las veces que quieras. Necesita que las migraciones ya hayan
# creado el rol omni_app (`make migrate`).
#
# Se conecta como el usuario DUEÑO de las tablas:
#   - con psql local si existe, usando MIGRATION_DATABASE_URL;
#   - si no hay psql, con `docker compose exec postgres psql` (entorno de desarrollo).
#
# Variables (con valores de desarrollo por defecto):
#   APP_DB_USER       usuario con login de la aplicación     (omni_api)
#   APP_DB_PASSWORD   su contraseña; SOLO para desarrollo/CI   (omni_api)
set -euo pipefail

cd "$(dirname "$0")/../.."
if [[ -f .env ]]; then
  set -a; source .env; set +a
fi

APP_DB_USER="${APP_DB_USER:-omni_api}"
APP_DB_PASSWORD="${APP_DB_PASSWORD:-omni_api}"
POSTGRES_USER="${POSTGRES_USER:-omni}"
POSTGRES_DB="${POSTGRES_DB:-omni}"

if [[ ! "$APP_DB_USER" =~ ^[a-z_][a-z0-9_]{0,62}$ ]]; then
  echo "APP_DB_USER '$APP_DB_USER' no es un nombre de rol válido (minúsculas, dígitos y _)" >&2
  exit 1
fi

run_psql() {
  if command -v psql >/dev/null && [[ -n "${MIGRATION_DATABASE_URL:-}" ]]; then
    psql "$MIGRATION_DATABASE_URL" "$@"
  else
    docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" "$@"
  fi
}

# \gexec ejecuta como sentencia cada fila del SELECT: así el nombre y la contraseña se citan
# con format(%I, %L) dentro de PostgreSQL y no se interpolan a mano.
run_psql -v ON_ERROR_STOP=1 -q -v app_user="$APP_DB_USER" -v app_password="$APP_DB_PASSWORD" <<'SQL'
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'omni_app') THEN
    RAISE EXCEPTION 'falta el rol omni_app: ejecuta antes las migraciones (make migrate)';
  END IF;
END $$;
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE', :'app_user', :'app_password')
  WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'app_user') \gexec
SELECT format('ALTER ROLE %I LOGIN PASSWORD %L NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE', :'app_user', :'app_password') \gexec
SELECT format('GRANT omni_app TO %I', :'app_user')
  WHERE NOT pg_has_role(:'app_user', 'omni_app', 'MEMBER') \gexec
SQL
echo "db-app-user: '$APP_DB_USER' listo (miembro de omni_app)"
