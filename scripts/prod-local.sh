#!/usr/bin/env bash
# Prueba en tu máquina la instalación de producción (deploy/compose, spec 0025) con imágenes
# construidas desde este clon, sin publicar nada:
#   bash scripts/prod-local.sh up     # https://localhost:8443 (certificado local de Caddy)
#   bash scripts/prod-local.sh down   # para todo (conserva los datos)
#   bash scripts/prod-local.sh smoke  # comprueba la instalación levantada (lo que hace el CI)
#   bash scripts/prod-local.sh reset  # para todo y borra datos, imágenes locales y .env.local
# Usa deploy/compose/.env.local y el proyecto omni-prod-local, así no toca tu entorno de
# desarrollo (puertos 8880, 8443 y 8026 para Mailpit). El chat web queda en
# https://widget.localhost:8443.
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


# smoke: lo que una persona haría la primera vez, contra la instalación levantada con `up`:
# HTTPS, primera empresa con el código del log, login, tiempo real por Caddy, un email,
# copia, restauración a un minuto, restauración en una instalación vacía y login de nuevo.
smoke() {
  local base=https://localhost:8443 jar code tenant csrf status
  jar="$(mktemp)"
  trap 'rm -f "$jar"' RETURN
  req() { curl -sk --noproxy localhost -b "$jar" -c "$jar" -H "Origin: $base" -H 'Content-Type: application/json' "$@"; }
  check() { [[ "$2" == "$3" ]] || { echo "FALLO $1: esperaba $3, llegó $2" >&2; exit 1; }; echo "ok    $1"; }

  check "healthz" "$(req -o /dev/null -w '%{http_code}' $base/healthz)" 200
  check "dashboard" "$(req -o /dev/null -w '%{http_code}' $base/inbox)" 200
  check "asset que no existe" "$(req -o /dev/null -w '%{http_code}' $base/assets/no-existe.js)" 404
  # El chat web desde su propio host (spec 0028): sdk.js, y nada del dashboard.
  wreq() { curl -sk --noproxy localhost --resolve widget.localhost:8443:127.0.0.1 "$@"; }
  check "chat web: sdk.js" "$(wreq -o /dev/null -w '%{http_code}' https://widget.localhost:8443/widget/sdk.js)" 200
  check "chat web: sin dashboard" "$(wreq -o /dev/null -w '%{http_code}' https://widget.localhost:8443/inbox)" 404
  code="$(compose logs api | grep -o '"setup_code":"[^"]*"' | tail -1 | cut -d'"' -f4)"
  [[ -n "$code" ]] || { echo "FALLO no encuentro setup_code en el log de api (¿ya estaba configurada?)" >&2; exit 1; }
  check "primera empresa (/setup)" "$(req -o /dev/null -w '%{http_code}' -X POST $base/api/v1/setup \
    -d "{\"code\":\"$code\",\"email\":\"admin@example.com\",\"display_name\":\"Admin\",\"password\":\"Prueba-local-12345\",\"tenant_name\":\"Empresa de prueba\"}")" 201
  login() { req -o /dev/null -w '%{http_code}' -X POST $base/api/v1/auth/login -d '{"email":"admin@example.com","password":"Prueba-local-12345"}'; }
  check "login" "$(login)" 200
  tenant="$(req $base/api/v1/me/tenants | grep -o '"id":"[^"]*"' | head -1 | cut -d'"' -f4)"
  csrf="$(awk '$6 == "__Host-omni_csrf" {print $7}' "$jar")"
  check "empresa activa" "$(req -o /dev/null -w '%{http_code}' -H "X-CSRF-Token: $csrf" -X POST $base/api/v1/me/active-tenant -d "{\"tenant_id\":\"$tenant\"}")" 200
  # Adjuntos (spec 0029): un visitante del chat web sube una imagen al S3 incluido, la envía
  # sin texto y el panel la descarga igual, byte a byte.
  check "adjuntos activos" "$(req $base/api/v1/attachments/settings | grep -o '"enabled":[a-z]*')" '"enabled":true'
  local inbox key token file id sum
  inbox="$(req -H "X-CSRF-Token: $csrf" -X POST $base/api/v1/inboxes \
    -d '{"provider":"webchat","name":"Chat de prueba","config":{"website_url":"https://tienda.example"},"credentials":{}}' \
    | grep -o '"id":"[^"]*"' | head -1 | cut -d'"' -f4)"
  key="$(req $base/api/v1/inboxes/$inbox/webchat/install | grep -o '"key":"[^"]*"' | cut -d'"' -f4)"
  local ua='Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/131.0 Safari/537.36' wbase=https://widget.localhost:8443
  token="$(wreq -A "$ua" -H 'Origin: https://tienda.example' -H "X-Omni-Widget: $key" -H 'Content-Type: application/json' \
    -X POST $wbase/widget/v1/session -d '{"page_url":"https://tienda.example/"}' | grep -o '"token":"[^"]*"' | cut -d'"' -f4)"
  [[ -n "$token" ]] || { echo "FALLO no pude abrir una sesión del chat web" >&2; exit 1; }
  vis() { wreq -A "$ua" -H "Origin: $wbase" -H "X-Omni-Widget: $key" -H "Authorization: Bearer $token" "$@"; }
  file="$(mktemp --suffix=.png)"
  echo 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==' | base64 -d > "$file"
  sum="$(sha256sum < "$file")"
  id="$(vis -F "file=@$file;type=image/png" $wbase/widget/v1/uploads | grep -o '"id":"[^"]*"' | head -1 | cut -d'"' -f4)"
  rm -f "$file"
  [[ -n "$id" ]] || { echo "FALLO el visitante no pudo subir la imagen" >&2; exit 1; }
  check "adjuntos: el visitante envía la imagen" "$(vis -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -X POST \
    $wbase/widget/v1/messages -d "{\"client_message_id\":\"$(cat /proc/sys/kernel/random/uuid)\",\"body\":\"\",\"attachment_ids\":[\"$id\"]}")" 201
  check "adjuntos: el panel descarga la misma imagen" "$(req $base/api/v1/attachments/$id/content | sha256sum)" "$sum"
  ws() { curl -sk --noproxy localhost -b "$jar" --http1.1 --max-time 3 -o /dev/null -w '%{http_code}' -H "Origin: $1" \
    -H 'Connection: Upgrade' -H 'Upgrade: websocket' -H 'Sec-WebSocket-Version: 13' \
    -H "Sec-WebSocket-Key: $(head -c 16 /dev/urandom | base64)" $base/api/v1/realtime || true; }
  check "tiempo real por Caddy" "$(ws $base)" 101
  check "tiempo real desde otro origen" "$(ws https://otro.example)" 403
  req -o /dev/null -X POST $base/api/v1/auth/password/forgot -d '{"email":"admin@example.com"}'
  for _ in $(seq 20); do
    status="$(curl -s --noproxy 127.0.0.1 http://127.0.0.1:8026/api/v1/messages | grep -o '"total":[0-9]*' | cut -d: -f2)"
    [[ "${status:-0}" -gt 0 ]] && break; sleep 1
  done
  check "email en Mailpit" "$([[ "${status:-0}" -gt 0 ]] && echo si)" si

  # Restauración a un minuto (spec 0047): copia base, una marca antes y otra después del
  # momento elegido; al restaurar a ese momento queda solo la primera.
  local pg=(compose exec -T postgres psql -U omni -d omni -v ON_ERROR_STOP=1 -Atq)
  scripts/backup.sh >/dev/null
  check "copia base" "$(compgen -G 'backups/base-*.tar.gz' >/dev/null && echo si)" si
  # Avisos al operador (spec 0047): la copia queda registrada y el WAL se archiva.
  local status; status="$(compose run --rm --no-deps -T cli ops status --json || true)"
  check "copia registrada" "$(grep -o '"check":"backup_age","state":"[a-z]*"' <<< "$status")" '"check":"backup_age","state":"ok"'
  check "archivo del WAL" "$(grep -o '"check":"wal_archive","state":"[a-z]*"' <<< "$status")" '"check":"wal_archive","state":"ok"'
  "${pg[@]}" -c "create table smoke_pitr (v text); insert into smoke_pitr values ('antes')"
  sleep 2; local at; at="$(date -u '+%Y-%m-%d %H:%M:%S') UTC"; sleep 2
  "${pg[@]}" -c "insert into smoke_pitr values ('despues')"
  OMNI_RESTORE_CONFIRM=restaurar scripts/restore.sh --at "$at" >/dev/null
  check "restaurar a un minuto" "$("${pg[@]}" -c "select string_agg(v, ',') from smoke_pitr")" antes
  "${pg[@]}" -c "drop table smoke_pitr"
  : > "$jar"
  check "login tras restaurar a un minuto" "$(login)" 200

  scripts/backup.sh
  local dump; dump="$(printf '%s\n' backups/omni-*.dump | sort -r | head -1)"
  echo "...   instalación vacía (down -v) y restauración de $dump"
  compose down -v >/dev/null 2>&1
  compose up -d --wait >/dev/null 2>&1
  OMNI_RESTORE_CONFIRM=restaurar scripts/restore.sh "$dump" >/dev/null 2>&1
  : > "$jar"
  check "login tras restaurar" "$(login)" 200
  check "instalación ya configurada" "$(req $base/api/v1/setup)" '{"available":false}'
  compose run --rm cli config check --connect >/dev/null
  echo "smoke: ok"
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
        env_set APP_PUBLIC_URL https://localhost:8443
        env_set WIDGET_PUBLIC_URL https://widget.localhost:8443 )
    fi
    compose up -d --wait
    compose run --rm cli config check --connect
    cat <<MSG

Listo: https://localhost:8443 (el navegador avisará del certificado local: acéptalo).
  Chat web: https://widget.localhost:8443/widget/sdk.js (acepta también su certificado).
  Primera empresa: abre https://localhost:8443/setup con el código de
    docker compose -p omni-prod-local logs api | grep setup_code
  Emails enviados: http://127.0.0.1:8026
  Copia y restauración: OMNI_ENV_FILE=.env.local COMPOSE_PROJECT_NAME=omni-prod-local \\
    COMPOSE_EXTRA="$COMPOSE_EXTRA" deploy/compose/scripts/backup.sh
MSG
    ;;
  smoke) smoke ;;
  down)  compose down ;;
  reset) compose down -v; rm -f .env.local; docker image rm -f omni:$VERSION omni-web:$VERSION ;;
  *) echo "uso: bash scripts/prod-local.sh up|smoke|down|reset" >&2; exit 2 ;;
esac
