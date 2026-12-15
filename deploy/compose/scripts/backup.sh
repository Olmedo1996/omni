#!/usr/bin/env bash
# Copia de seguridad de la base de datos: backups/omni-<fecha>.dump (pg_dump -Fc) y su
# .sha256. Conserva las BACKUP_KEEP más nuevas (7 por defecto). Diaria con cron:
#   15 3 * * * /ruta/a/deploy/compose/scripts/backup.sh >> /var/log/omni-backup.log 2>&1
# .env NO entra en la copia: guárdalo aparte y cifrado (tiene las claves de cifrado).
# shellcheck source=deploy/compose/scripts/lib.sh
source "$(dirname "$0")/lib.sh"
require_env
lock backup

keep="$(env_get BACKUP_KEEP)"; keep="${keep:-7}"
[[ "$keep" =~ ^[1-9][0-9]*$ ]] || die "BACKUP_KEEP debe ser un número mayor que 0"
user="$(env_get POSTGRES_USER)"; user="${user:-omni}"
db="$(env_get POSTGRES_DB)"; db="${db:-omni}"

umask 077
mkdir -p backups
chmod 700 backups
name="omni-$(date -u +%Y%m%d-%H%M%S).dump"
partial="backups/.$name.partial"
trap 'rm -f "$partial"' EXIT

# Dentro del contenedor, por el socket local: la contraseña no pasa por la línea de comandos.
compose exec -T postgres pg_dump -U "$user" -d "$db" -Fc > "$partial"
[[ -s "$partial" ]] || die "pg_dump no escribió nada"
mv "$partial" "backups/$name"
(cd backups && sha256sum "$name" > "$name.sha256")

# Borra las copias más viejas (el nombre lleva la fecha UTC, así que ordenar por nombre es
# ordenar por fecha).
mapfile -t old < <(printf '%s\n' backups/omni-*.dump | sort -r | tail -n +"$((keep + 1))")
for f in "${old[@]}"; do rm -f "$f" "$f.sha256"; done

echo "copia: $COMPOSE_DIR/backups/$name ($(du -h "backups/$name" | cut -f1)); se conservan $keep"
