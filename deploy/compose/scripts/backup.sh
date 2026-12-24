#!/usr/bin/env bash
# Copias de seguridad (specs 0025 y 0047). Diaria con cron:
#   15 3 * * *    /ruta/a/deploy/compose/scripts/backup.sh >> /var/log/omni-backup.log 2>&1
#   */15 * * * *  /ruta/a/deploy/compose/scripts/backup.sh --sync >> /var/log/omni-backup.log 2>&1
# Sin opciones hace:
#   1. backups/omni-<fecha>.dump: copia lógica (pg_dump -Fc) para mover o restaurar entera.
#   2. backups/base-<fecha>.tar.gz: copia base (pg_basebackup) para restaurar a un minuto
#      con restore.sh --at, junto con el WAL que Postgres archiva cada minuto.
#   3. backups/attachments/: los adjuntos del servicio s3 incluido.
#   4. Con BACKUP_S3_BUCKET en .env, todo lo anterior y el WAL a ese bucket externo.
# --sync hace solo el paso 4 (para subir el WAL nuevo cada pocos minutos).
# Conserva las BACKUP_KEEP copias más nuevas de cada tipo (7 por defecto) y el WAL que hace
# falta para ellas. .env NO entra en la copia: guárdalo aparte y cifrado.
# shellcheck source=deploy/compose/scripts/lib.sh
source "$(dirname "$0")/lib.sh"
require_env
lock backup

sync_only=false
case "${1:-}" in
  "") ;;
  --sync) sync_only=true ;;
  *) die "uso: ./scripts/backup.sh [--sync]" ;;
esac

keep="$(env_get BACKUP_KEEP)"; keep="${keep:-7}"
[[ "$keep" =~ ^[1-9][0-9]*$ ]] || die "BACKUP_KEEP debe ser un número mayor que 0"
user="$(env_get POSTGRES_USER)"; user="${user:-omni}"
db="$(env_get POSTGRES_DB)"; db="${db:-omni}"
walarchive=/var/lib/postgresql/walarchive

umask 077
mkdir -p backups
chmod 700 backups
stamp="$(date -u +%Y%m%d-%H%M%S)"
partial=""
total=0

# finish: borra lo que quedó a medias y, salvo con --sync, registra el resultado para los
# avisos al operador (spec 0047: omni ops status y OPS_ALERT_EMAIL).
finish() {
  local rc=$? result=--ok
  [[ -n "$partial" ]] && rm -f "$partial"
  $sync_only && return
  (( rc == 0 )) || result=--failed
  compose run --rm --no-deps -T cli ops backup-done "$result" --bytes "$total" >/dev/null 2>&1 \
    || echo "aviso: no pude registrar la copia para los avisos (omni ops backup-done)" >&2
}
trap finish EXIT

# prune GLOB: borra las copias más viejas que coinciden con GLOB y sus archivos .sha256 e
# .info (el nombre lleva la fecha UTC, así que ordenar por nombre es ordenar por fecha).
prune() {
  local f
  mapfile -t old < <(compgen -G "$1" | sort -r | tail -n +"$((keep + 1))")
  for f in "${old[@]}"; do rm -f "$f" "$f.sha256" "$f.info"; done
}

logical_backup() {
  local name="omni-$stamp.dump"
  partial="backups/.$name.partial"
  # Dentro del contenedor, por el socket local: la contraseña no pasa por la línea de comandos.
  compose exec -T postgres pg_dump -U "$user" -d "$db" -Fc > "$partial"
  [[ -s "$partial" ]] || die "pg_dump no escribió nada"
  mv "$partial" "backups/$name"; partial=""
  (cd backups && sha256sum "$name" > "$name.sha256")
  total=$((total + $(stat -c %s "backups/$name")))
  prune "backups/omni-*.dump"
  echo "copia: $COMPOSE_DIR/backups/$name ($(du -h "backups/$name" | cut -f1)); se conservan $keep"
}

base_backup() {
  local archiving name wal
  archiving="$(compose exec -T postgres psql -U "$user" -d "$db" -Atqc 'show archive_mode')"
  if [[ "$archiving" != on ]]; then
    echo "copia base: se omite, Postgres todavía no archiva el WAL (docker compose up -d lo activa)"
    return
  fi
  name="base-$stamp.tar.gz"
  partial="backups/.$name.partial"
  # -X none: el WAL de la copia lo trae el archivo; pg_basebackup espera a que esté archivado.
  compose exec -T postgres pg_basebackup -U "$user" -D - -Ft -X none -z --checkpoint=fast > "$partial"
  [[ -s "$partial" ]] || die "pg_basebackup no escribió nada"
  wal="$(tar xzf "$partial" -O backup_label | awk '/^START WAL LOCATION/ { gsub(/[()]/, ""); print $NF }')"
  [[ "$wal" =~ ^[0-9A-F]{24}$ ]] || die "no encuentro el primer segmento del WAL en la copia base"
  mv "$partial" "backups/$name"; partial=""
  (cd backups && sha256sum "$name" > "$name.sha256")
  total=$((total + $(stat -c %s "backups/$name")))
  printf 'end=%s\nwal=%s\n' "$(date -u '+%Y-%m-%d %H:%M:%S')" "$wal" > "backups/$name.info"
  prune "backups/base-*.tar.gz"

  # El WAL más viejo que la copia base más vieja que se conserva ya no sirve.
  local oldest
  oldest="$(compgen -G 'backups/base-*.tar.gz.info' | sort | head -1)"
  wal="$(awk -F= '$1 == "wal" { print $2 }' "$oldest")"
  compose exec -T postgres pg_archivecleanup -x .gz "$walarchive" "$wal"
  echo "copia base: $COMPOSE_DIR/backups/$name ($(du -h "backups/$name" | cut -f1)); se conservan $keep"
}

# Los adjuntos del servicio s3 incluido, archivo por archivo (solo baja lo nuevo). Si usas
# tu propio S3 (AWS, R2, B2), sus copias son las de tu proveedor.
attachments_backup() {
  local endpoint
  endpoint="$(env_get S3_ENDPOINT)"
  [[ -z "$endpoint" || "$endpoint" == http://s3:9000 ]] || return 0
  mkdir -p backups/attachments
  compose run --rm --no-deps -T backup-s3 \
    'aws --endpoint-url "$ATTACHMENTS_ENDPOINT" s3 sync --delete --only-show-errors "s3://$ATTACHMENTS_BUCKET" /backups/attachments'
  echo "adjuntos: $COMPOSE_DIR/backups/attachments ($(du -sh backups/attachments | cut -f1))"
}

# Todo a un bucket externo, si BACKUP_S3_BUCKET está en .env. --delete aplica la misma
# retención; activa el versionado o el bloqueo de objetos del bucket para que un borrado en
# el servidor no borre también la copia externa.
offsite_sync() {
  [[ -n "$(env_get BACKUP_S3_BUCKET)" ]] || return 0
  [[ -n "$(env_get BACKUP_S3_ACCESS_KEY)" && -n "$(env_get BACKUP_S3_SECRET_KEY)" ]] \
    || die "BACKUP_S3_BUCKET necesita BACKUP_S3_ACCESS_KEY y BACKUP_S3_SECRET_KEY en .env"
  compose run --rm --no-deps -T backup-s3 '
    set -e
    export AWS_ACCESS_KEY_ID="$BACKUP_S3_ACCESS_KEY" AWS_SECRET_ACCESS_KEY="$BACKUP_S3_SECRET_KEY" AWS_DEFAULT_REGION="$BACKUP_S3_REGION"
    unset BACKUP_S3_SECRET_KEY
    ep=""; [ -n "$BACKUP_S3_ENDPOINT" ] && ep="--endpoint-url $BACKUP_S3_ENDPOINT"
    aws $ep s3 sync --delete --only-show-errors --exclude ".*" --exclude "*/.*" /backups "s3://$BACKUP_S3_BUCKET/omni/backups"
    if [ -d /pgdata/walarchive ]; then
      aws $ep s3 sync --delete --only-show-errors --exclude ".*" /pgdata/walarchive "s3://$BACKUP_S3_BUCKET/omni/walarchive"
    fi'
  echo "copia externa: s3://$(env_get BACKUP_S3_BUCKET)/omni al día"
}

if ! $sync_only; then
  logical_backup
  base_backup
  attachments_backup
fi
offsite_sync
