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
# .env rellena lo que falte; lo que ya está en el entorno gana (como en docker compose).
if [[ -f .env ]]; then
  saved="$(export -p)"
  set -a; source .env; set +a
  eval "$saved"
fi

APP_DB_USER="${APP_DB_USER:-omni_api}"
APP_DB_PASSWORD="${APP_DB_PASSWORD:-omni_api}"
POSTGRES_USER="${POSTGRES_USER:-omni}"
POSTGRES_DB="${POSTGRES_DB:-omni}"

if [[ ! "$APP_DB_USER" =~ ^[a-z_][a-z0-9_]{0,62}$ ]]; then
  echo "APP_DB_USER '$APP_DB_USER' no es un nombre de rol válido (minúsculas, dígitos y _)" >&2
  exit 1
fi

# La contraseña viaja por variable de entorno (\getenv), no como argumento: los argumentos
# se ven en `ps` desde cualquier usuario de la máquina.
export APP_DB_USER APP_DB_PASSWORD
run_psql() {
  if command -v psql >/dev/null && [[ -n "${MIGRATION_DATABASE_URL:-}" ]]; then
    psql "$MIGRATION_DATABASE_URL" "$@"
  else
    docker compose exec -T -e APP_DB_USER -e APP_DB_PASSWORD postgres \
      psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" "$@"
  fi
}

# \gexec ejecuta como sentencia cada fila del SELECT: así el nombre y la contraseña se citan
# con format(%I, %L) dentro de PostgreSQL y no se interpolan a mano.
run_psql -v ON_ERROR_STOP=1 -q <<'SQL'
\getenv app_user APP_DB_USER
\getenv app_password APP_DB_PASSWORD
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'omni_app') THEN
    RAISE EXCEPTION 'falta el rol omni_app: ejecuta antes las migraciones (make migrate)';
  END IF;
END $$;
-- Nunca convertir en usuario de aplicación a un rol que ya existe con más poder: el script
-- le quitaría SUPERUSER, o la RLS no se le aplicaría (dueño de tablas).
SELECT format('DO $x$ BEGIN RAISE EXCEPTION %L; END $x$',
              rolname || ' ya existe y es superusuario, dueño de objetos o quien ejecuta el script: elige otro APP_DB_USER')
  FROM pg_roles r
 WHERE r.rolname = :'app_user'
   AND (r.rolsuper OR r.rolbypassrls OR r.rolname = current_user
        OR EXISTS (SELECT 1 FROM pg_class c WHERE c.relowner = r.oid)
        OR EXISTS (SELECT 1 FROM pg_namespace n WHERE n.nspowner = r.oid)) \gexec
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE', :'app_user', :'app_password')
  WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'app_user') \gexec
SELECT format('ALTER ROLE %I LOGIN PASSWORD %L NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE', :'app_user', :'app_password') \gexec
SELECT format('GRANT omni_app TO %I', :'app_user')
  WHERE NOT pg_has_role(:'app_user', 'omni_app', 'MEMBER') \gexec
SQL
echo "db-app-user: '$APP_DB_USER' listo (miembro de omni_app)"
