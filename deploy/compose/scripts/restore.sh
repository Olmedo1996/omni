#!/usr/bin/env bash
# Restaura una copia de backup.sh. BORRA los datos actuales de la base de datos.
#   ./scripts/restore.sh backups/omni-20261215-031500.dump
# Necesita el mismo .env de la instalación que hizo la copia (las claves de cifrado).
# Sin preguntar (CI): OMNI_RESTORE_CONFIRM=restaurar.
# shellcheck source=deploy/compose/scripts/lib.sh
source "$(dirname "$0")/lib.sh"
require_env
lock restore

dump="${1:-}"
[[ -n "$dump" ]] || die "uso: ./scripts/restore.sh backups/omni-<fecha>.dump"
[[ "$dump" = /* ]] || dump="$COMPOSE_DIR/$dump"
[[ -f "$dump" ]] || die "no existe $dump"
[[ -f "$dump.sha256" ]] || die "falta $dump.sha256: no puedo comprobar que la copia esté entera"
(cd "$(dirname "$dump")" && sha256sum -c --quiet "$(basename "$dump").sha256") || die "la suma no coincide: la copia está dañada"

user="$(env_get POSTGRES_USER)"; user="${user:-omni}"
db="$(env_get POSTGRES_DB)"; db="${db:-omni}"

if [[ "${OMNI_RESTORE_CONFIRM:-}" != restaurar ]]; then
  echo "Esto BORRA la base de datos '$db' y la reemplaza por $(basename "$dump")."
  read -r -p 'Escribe "restaurar" para continuar: ' answer
  [[ "$answer" == restaurar ]] || die "cancelado"
fi

echo "Parando web, api y worker ..."
compose stop web api worker
compose up -d --wait postgres

echo "Recreando la base de datos ..."
compose exec -T postgres psql -U "$user" -d postgres -v ON_ERROR_STOP=1 -q \
  -c "DROP DATABASE IF EXISTS \"$db\" WITH (FORCE)" \
  -c "CREATE DATABASE \"$db\" OWNER \"$user\""
# Los roles son del servidor, no de la copia: omni_app tiene que existir antes de restaurar
# los permisos que se le dieron (una instalación nueva aún no lo tiene).
compose exec -T postgres psql -U "$user" -d "$db" -v ON_ERROR_STOP=1 -q -c \
  "DO \$\$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'omni_app') THEN CREATE ROLE omni_app NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE; END IF; END \$\$"

echo "Restaurando ..."
compose exec -T postgres pg_restore -U "$user" -d "$db" --exit-on-error < "$dump"

echo "Migrando y arrancando ..."
compose up -d --wait
echo "restaurado: $(basename "$dump")"
