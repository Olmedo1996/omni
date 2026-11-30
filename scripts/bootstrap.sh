#!/usr/bin/env bash
# Prepara el repo después de instalar el sistema base (scripts/setup/*).
# Es idempotente: puedes ejecutarlo tantas veces como quieras.
set -euo pipefail
cd "$(dirname "$0")/.."

say() { printf "\n\033[1;36m==> %s\033[0m\n" "$*"; }

say "Instalando herramientas fijadas en mise.toml"
if ! command -v mise >/dev/null; then
  echo "mise no está instalado. Ejecuta primero scripts/setup/<tu-sistema>." >&2
  exit 1
fi
mise trust --yes . >/dev/null 2>&1 || mise trust .
mise install

say "Archivo .env"
if [ ! -f .env ]; then
  cp .env.example .env
  key="$(head -c 32 /dev/urandom | base64)"
  # sustituye la línea ENCRYPTION_KEY= vacía por una clave aleatoria de desarrollo
  tmp="$(mktemp)"; sed "s|^ENCRYPTION_KEY=$|ENCRYPTION_KEY=${key}|" .env > "$tmp" && mv "$tmp" .env
  echo "Creado .env a partir de .env.example"
else
  # Tras un git pull pueden aparecer variables nuevas en .env.example: se añaden las que falten
  # (con su valor de ejemplo) sin tocar las que ya tienes.
  added=0
  while IFS= read -r line; do
    case "$line" in ''|'#'*) continue ;; esac
    k="${line%%=*}"
    if ! grep -q "^${k}=" .env; then echo "$line" >> .env; added=$((added+1)); fi
  done < .env.example
  echo ".env ya existe; variables nuevas añadidas: ${added}"
fi
# Secretos aleatorios de desarrollo para los webhooks (solo si están vacíos)
fill_secret() { # fill_secret <VAR>
  if grep -q "^$1=$" .env; then
    v="$(head -c 24 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 32)"
    tmp="$(mktemp)"; sed "s|^$1=$|$1=${v}|" .env > "$tmp" && mv "$tmp" .env
  fi
}
fill_secret TELEGRAM_WEBHOOK_SECRET
fill_secret WHATSAPP_WEBHOOK_VERIFY_TOKEN

say "Notas personales para Claude (CLAUDE.local.md, ignorado por git)"
if [ ! -f CLAUDE.local.md ]; then
  cp scripts/templates/CLAUDE.local.md.tpl CLAUDE.local.md
  echo "Creado CLAUDE.local.md: añade ahí tus referencias privadas de UX"
fi
mkdir -p docs/research/private

say "Permisos de los hooks de Claude Code"
chmod +x .claude/hooks/*.sh scripts/*.sh scripts/setup/*.sh scripts/channels/*.sh scripts/reference/*.sh

say "Git"
if [ ! -d .git ]; then git init -b main; fi
git config core.hooksPath .githooks 2>/dev/null || true

say "Listo. Siguiente paso: make doctor && make infra-up"
