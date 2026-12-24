#!/bin/sh
# restore_command de Postgres (spec 0047): devuelve el segmento %f del archivo del WAL en
# %p. Si no está, sale con error y Postgres entiende que no hay más.
set -eu
src="/var/lib/postgresql/walarchive/$1.gz"
[ -f "$src" ] || exit 1
gzip -dc "$src" > "$2"
