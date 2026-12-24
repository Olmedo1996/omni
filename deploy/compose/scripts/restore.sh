#!/usr/bin/env bash
# Restaura una copia de backup.sh. Dos formas:
#   ./scripts/restore.sh backups/omni-20261215-031500.dump   # la copia lógica entera:
#       BORRA los datos actuales de la base de datos
#   ./scripts/restore.sh --at "2026-12-24 16:59"             # a un minuto (spec 0047), con
#       la copia base y el WAL archivado; la hora es la del servidor, o con zona: "... -03:00".
#       Los datos actuales no se borran: quedan apartados en el volumen pgdata.
# Necesita el mismo .env de la instalación que hizo la copia (las claves de cifrado).
# Sin preguntar (CI): OMNI_RESTORE_CONFIRM=restaurar.
# shellcheck source=deploy/compose/scripts/lib.sh
source "$(dirname "$0")/lib.sh"
require_env
lock restore

user="$(env_get POSTGRES_USER)"; user="${user:-omni}"
db="$(env_get POSTGRES_DB)"; db="${db:-omni}"

confirm() {
  if [[ "${OMNI_RESTORE_CONFIRM:-}" != restaurar ]]; then
    echo "$1"
    read -r -p 'Escribe "restaurar" para continuar: ' answer
    [[ "$answer" == restaurar ]] || die "cancelado"
  fi
}

psql_db() { compose exec -T postgres psql -U "$user" -d "$db" -v ON_ERROR_STOP=1 -Atq "$@"; }
# archived: el último segmento del WAL que Postgres archivó ("" si ninguno).
archived() { psql_db -c "select coalesce(last_archived_wal, '') from pg_stat_archiver"; }

# restore_at "fecha hora": restauración a un punto en el tiempo.
restore_at() {
  local at="$1" target target_epoch base="" info end_epoch
  [[ -n "$at" ]] || die 'uso: ./scripts/restore.sh --at "2026-12-24 16:59"'
  target="$(date -u -d "$at" '+%Y-%m-%d %H:%M:%S')" || die "no entiendo la fecha \"$at\""
  target_epoch="$(date -u -d "$target UTC" +%s)"
  (( target_epoch <= $(date -u +%s) )) || die "$at todavía no pasó"

  # La copia base más nueva que terminó antes del momento pedido.
  while read -r info; do
    end_epoch="$(date -u -d "$(awk -F= '$1 == "end" { print $2 }' "$info") UTC" +%s)"
    if (( end_epoch <= target_epoch )); then base="${info%.info}"; break; fi
  done < <(compgen -G 'backups/base-*.tar.gz.info' | sort -r)
  [[ -n "$base" ]] || die "no hay una copia base terminada antes de $at (UTC $target): ./scripts/backup.sh hace una"
  [[ -f "$base.sha256" ]] || die "falta $base.sha256: no puedo comprobar que la copia esté entera"
  (cd backups && sha256sum -c --quiet "$(basename "$base").sha256") || die "la suma no coincide: $base está dañada"

  confirm "Esto vuelve la base de datos '$db' a $at (UTC $target) desde $(basename "$base") y el WAL archivado.
Lo que cambió después se pierde de la base activa; los datos actuales quedan apartados."

  echo "Parando web, api y worker ..."
  compose stop web api worker
  compose up -d --wait postgres
  # Una transacción después del momento pedido (Postgres se detiene en la primera que lo
  # pasa) y el segmento actual archivado, así el WAL llega hasta ahora.
  local seg
  psql_db -c 'select txid_current()' >/dev/null
  seg="$(psql_db -c 'select pg_walfile_name(pg_switch_wal())')"
  for _ in $(seq 120); do
    [[ ! "$(archived)" < "$seg" ]] && break
    sleep 1
  done
  [[ "$(archived)" < "$seg" ]] \
    && die "Postgres no archivó el WAL actual ($seg): mira docker compose logs postgres. No se cambió nada; docker compose up -d vuelve a arrancar todo"

  local aside
  aside="antes-$(date -u +%Y%m%d-%H%M%S)"
  echo "Apartando los datos actuales en pgdata/$aside y extrayendo la copia base ..."
  compose stop postgres
  compose run --rm --no-deps -T --user root --entrypoint sh \
    -e TARGET="$target" -e ASIDE="$aside" postgres -c '
      set -e
      cd /var/lib/postgresql
      mv "$PGDATA" "$ASIDE"
      mkdir -p "$PGDATA"
      tar xzf - -C "$PGDATA"
      touch "$PGDATA/recovery.signal"
      printf "%s\n" "recovery_target_time = '"'"'$TARGET+00'"'"'" "recovery_target_action = '"'"'promote'"'"'" \
        >> "$PGDATA/postgresql.auto.conf"
      chown -R postgres:postgres "$PGDATA"
      chmod 700 "$PGDATA"' < "$base"

  echo "Reproduciendo el WAL hasta $target UTC ..."
  compose up -d postgres
  local done=false
  for _ in $(seq 600); do
    if [[ "$(psql_db -c 'select pg_is_in_recovery()' 2>/dev/null)" == f ]]; then done=true; break; fi
    # Sin WAL hasta el momento pedido Postgres no arranca (y el compose lo reinicia).
    if compose logs --no-color --since 10m postgres 2>/dev/null | grep -q 'recovery ended before configured recovery target'; then break; fi
    sleep 1
  done
  if ! $done; then
    echo "La restauración no terminó; vuelvo a los datos de antes ..." >&2
    compose logs --no-color --tail=30 postgres >&2 || true
    compose stop postgres
    compose run --rm --no-deps -T --user root --entrypoint sh -e ASIDE="$aside" postgres -c '
      set -e
      cd /var/lib/postgresql
      rm -rf "$PGDATA"
      mv "$ASIDE" "$PGDATA"'
    compose up -d --wait
    die "no se pudo restaurar a $at; los datos quedaron como estaban"
  fi
  psql_db -c 'alter system reset recovery_target_time' -c 'alter system reset recovery_target_action' -c 'select pg_reload_conf()' >/dev/null

  echo "Migrando y arrancando ..."
  compose up -d --wait
  echo "restaurado a $at (UTC $target) desde $(basename "$base")"
  echo "Los datos de antes quedaron en el volumen pgdata, carpeta $aside. Cuando estés seguro, bórrala con:"
  echo "  docker compose run --rm --no-deps --user root --entrypoint rm postgres -rf /var/lib/postgresql/$aside"
}

if [[ "${1:-}" == --at ]]; then
  restore_at "${2:-}"
  exit 0
fi

dump="${1:-}"
[[ -n "$dump" ]] || die "uso: ./scripts/restore.sh backups/omni-<fecha>.dump  o  ./scripts/restore.sh --at \"<fecha hora>\""
[[ "$dump" = /* ]] || dump="$COMPOSE_DIR/$dump"
[[ -f "$dump" ]] || die "no existe $dump"
[[ -f "$dump.sha256" ]] || die "falta $dump.sha256: no puedo comprobar que la copia esté entera"
(cd "$(dirname "$dump")" && sha256sum -c --quiet "$(basename "$dump").sha256") || die "la suma no coincide: la copia está dañada"

confirm "Esto BORRA la base de datos '$db' y la reemplaza por $(basename "$dump")."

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
