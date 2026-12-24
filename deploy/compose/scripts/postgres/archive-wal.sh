#!/bin/sh
# archive_command de Postgres (spec 0047): guarda el segmento %p como %f.gz en el archivo
# del WAL, dentro del volumen pgdata. Corre dentro del contenedor postgres.
# Repetirlo es seguro: si el segmento ya está con el mismo contenido, termina bien; si está
# con otro contenido, falla y Postgres lo guarda hasta que alguien lo mire.
set -eu
src="$1"; name="$2"
dir=/var/lib/postgresql/walarchive
dst="$dir/$name.gz"
mkdir -p "$dir"
if [ -f "$dst" ]; then
  [ "$(gzip -dc "$dst" | sha256sum)" = "$(sha256sum < "$src")" ] && exit 0
  echo "archive-wal: $name ya está archivado con otro contenido" >&2
  exit 1
fi
tmp="$dir/.$name.tmp"
gzip -c "$src" > "$tmp"
sync "$tmp"
mv "$tmp" "$dst"
