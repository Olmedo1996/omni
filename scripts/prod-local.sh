#!/usr/bin/env bash
# Prueba en tu máquina la instalación de producción (deploy/compose, spec 0025) con imágenes
# construidas desde este clon, sin publicar nada:
#   bash scripts/prod-local.sh up     # https://localhost:8443 (certificado local de Caddy)
#   bash scripts/prod-local.sh down   # para todo (conserva los datos)
#   bash scripts/prod-local.sh reset  # para todo y borra datos, imágenes locales y .env.local
# Usa deploy/compose/.env.local y el proyecto omni-prod-local, así no toca tu entorno de
# desarrollo (puertos 8880, 8443 y 8026 para Mailpit).
set -euo pipefail
cd "$(dirname "$0")/../deploy/compose"
export OMNI_ENV_FILE=.env.local COMPOSE_PROJECT_NAME=omni-prod-local
export COMPOSE_EXTRA="-f docker-compose.yml -f docker-compose.build.yml --profile mail-test"
VERSION=local
# shellcheck disable=SC2086 # COMPOSE_EXTRA son varias opciones a propósito
compose() { docker compose --env-file .env.local $COMPOSE_EXTRA "$@"; }

build() {
  local ca=()
  # Detrás de un proxy que intercepta TLS: SSL_CERT_FILE con su CA para npm y Go.
  [[ -n "${SSL_CERT_FILE:-}" && -f "${SSL_CERT_FILE}" ]] && ca=(--secret "id=ca,src=$SSL_CERT_FILE")
  docker build "${ca[@]}" --build-arg VERSION=$VERSION -t omni:$VERSION ../..
  docker build "${ca[@]}" --build-arg VERSION=$VERSION -t omni-web:$VERSION ../../web
}

case "${1:-}" in
  up)
    build
    if [[ ! -f .env.local ]]; then
      NONINTERACTIVE=1 ALLOW_ANY_VERSION=1 OMNI_VERSION=$VERSION OMNI_IMAGE=omni OMNI_WEB_IMAGE=omni-web \
        DOMAIN=localhost ACME_EMAIL=local@example.com \
        SMTP_HOST=mailpit SMTP_PORT=1025 SMTP_TLS=none SMTP_FROM="Omni <no-reply@localhost>" \
        bash scripts/init-env.sh >/dev/null
      # shellcheck source=deploy/compose/scripts/lib.sh
      ( source scripts/lib.sh
        env_set HTTP_PORT 8880; env_set HTTPS_PORT 8443; env_set MAILPIT_UI_PORT 8026
        env_set APP_PUBLIC_URL https://localhost:8443 )
    fi
    compose up -d --wait
    compose run --rm cli config check --connect
    cat <<MSG

Listo: https://localhost:8443 (el navegador avisará del certificado local: acéptalo).
  Primera empresa: abre https://localhost:8443/setup con el código de
    docker compose -p omni-prod-local logs api | grep setup_code
  Emails enviados: http://127.0.0.1:8026
  Copia y restauración: OMNI_ENV_FILE=.env.local COMPOSE_PROJECT_NAME=omni-prod-local \\
    COMPOSE_EXTRA="$COMPOSE_EXTRA" deploy/compose/scripts/backup.sh
MSG
    ;;
  down)  compose down ;;
  reset) compose down -v; rm -f .env.local; docker image rm -f omni:$VERSION omni-web:$VERSION ;;
  *) echo "uso: bash scripts/prod-local.sh up|down|reset" >&2; exit 2 ;;
esac
