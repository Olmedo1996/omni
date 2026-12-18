#!/usr/bin/env bash
# Actualiza (o vuelve) a una versión: copia de seguridad, OMNI_VERSION en .env, descarga
# las imágenes y arranca. El servicio migrate corre antes que api y worker.
#   ./scripts/upgrade.sh v0.2.0
# Volver atrás: ./scripts/upgrade.sh <versión anterior> (y, si la nueva cambió datos de forma
# incompatible, ./scripts/restore.sh con la copia que hizo este script).
# shellcheck source=deploy/compose/scripts/lib.sh
source "$(dirname "$0")/lib.sh"
require_env
lock upgrade

new="${1:-}"
[[ "$new" =~ ^v[0-9] || "${ALLOW_ANY_VERSION:-}" == 1 ]] || die "uso: ./scripts/upgrade.sh v0.2.0 (una etiqueta; nunca latest)"
old="$(env_get OMNI_VERSION)"
[[ "$new" != "$old" ]] || die "ya estás en $new"

echo "1/4 copia de seguridad"
"$COMPOSE_DIR/scripts/backup.sh"
latest="$(printf '%s\n' backups/omni-*.dump | sort -r | head -1)"

echo "2/4 $old → $new"
env_set OMNI_VERSION "$new"

# Una versión nueva puede pedir secretos que el .env aún no tiene (S3_SECRET_KEY llegó con
# la 0029): se generan con la imagen nueva solo los que faltan; los existentes no se tocan.
image="$(env_get OMNI_IMAGE)"; image="${image:-ghcr.io/olmedo1996/omni}:$new"
if ! secrets="$(docker run --rm "$image" config secrets)"; then
  env_set OMNI_VERSION "$old"
  die "no pude ejecutar $image; sigues en $old sin cambios"
fi
while IFS= read -r line; do
  [[ "$line" == *=* && -z "$(env_get "${line%%=*}")" ]] || continue
  env_set "${line%%=*}" "${line#*=}"
  echo "    secreto nuevo en .env: ${line%%=*}"
done <<< "$secrets"

echo "3/4 descargando imágenes"
if ! compose pull migrate api worker web; then
  env_set OMNI_VERSION "$old"
  die "no pude descargar $new; sigues en $old sin cambios"
fi

echo "4/4 migrando y arrancando"
if ! compose up -d --wait; then
  cat >&2 <<MSG
error: $new no arrancó bien. Mira qué pasó:
  docker compose logs --tail=100 migrate api
Para volver a $old:
  ./scripts/upgrade.sh $old
Si $new ya cambió datos de forma incompatible, restaura la copia del paso 1:
  ./scripts/restore.sh $latest
MSG
  exit 1
fi
echo "actualizado a $new"
