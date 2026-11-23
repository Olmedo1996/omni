#!/usr/bin/env bash
# PreToolUse: bloquea edición de archivos generados, secretos y migraciones ya fusionadas.
# Recibe JSON por stdin. Exit 2 = bloquear (stderr se muestra a Claude).
set -euo pipefail
input="$(cat)"
file="$(printf '%s' "$input" | jq -r '.tool_input.file_path // empty')"
[ -z "$file" ] && exit 0
rel="${file#"$CLAUDE_PROJECT_DIR"/}"

case "$rel" in
  web/packages/api-client/*|*.gen.go|*.sql.go|internal/*/sqlc/*)
    echo "Bloqueado: '$rel' es código generado. Cambia el contrato (contracts/) o la consulta (db/queries/) y ejecuta 'make gen'." >&2
    exit 2 ;;
  .env|.env.*|*/secrets/*)
    echo "Bloqueado: '$rel' contiene secretos. No se editan desde Claude." >&2
    exit 2 ;;
  migrations/*.sql)
    # Si la migración ya existe en main, es inmutable: crea una nueva.
    if git -C "$CLAUDE_PROJECT_DIR" cat-file -e "origin/main:$rel" 2>/dev/null; then
      echo "Bloqueado: la migración '$rel' ya está en main. Crea una migración nueva con 'goose create <nombre> sql'." >&2
      exit 2
    fi ;;
esac
exit 0
