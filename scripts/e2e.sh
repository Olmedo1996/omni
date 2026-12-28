#!/usr/bin/env bash
# E2E completo con Playwright: el mismo recorrido en local (`make e2e`) y en el CI.
# Levanta el backend con los proveedores falsos, espera /readyz, corre Playwright y lo apaga todo al salir.
#
#   E2E_INFRA=compose   (por defecto) levanta PostgreSQL, Valkey, S3 y Mailpit con docker compose.
#   E2E_INFRA=external  usa la infraestructura que ya está corriendo (los services del CI).
#
# Los argumentos se pasan a Playwright: `make e2e ARGS="e2e/whatsapp.spec.ts"`.
set -euo pipefail

cd "$(dirname "$0")/.."

API_PORT="${API_PORT:-8080}"
WORK="$(mktemp -d)"
PIDS=()

cleanup() {
  local code=$?
  for pid in "${PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  wait 2>/dev/null || true
  if [ "$code" -ne 0 ]; then
    for log in "$WORK"/*.log; do
      [ -f "$log" ] || continue
      echo "---- $(basename "$log") ----"
      tail -n 200 "$log"
    done
  fi
  rm -rf "$WORK"
  exit "$code"
}
trap cleanup EXIT INT TERM

if curl -fsS -o /dev/null "http://localhost:${API_PORT}/readyz" 2>/dev/null; then
  echo "e2e: ya hay un backend en :${API_PORT} (¿make dev?). Páralo antes: el E2E arranca el suyo con los proveedores falsos." >&2
  exit 1
fi

# Configuración del recorrido. Pisa lo que venga de .env para que el resultado no dependa de él.
export APP_ENV=development
export SIGNUP_ENABLED=true
export MIGRATION_DATABASE_URL="${MIGRATION_DATABASE_URL:-postgres://omni:omni@localhost:5432/omni?sslmode=disable}"
export DATABASE_URL="${DATABASE_URL:-postgres://omni_api:omni_api@localhost:5432/omni?sslmode=disable}"
export WHATSAPP_ENABLED=true
export WHATSAPP_GRAPH_BASE_URL=http://127.0.0.1:9099
# Mosaicos del mapa (spec 0029): Playwright los sirve en el navegador; nunca se pide a OpenStreetMap.
export MAP_TILES_URL='https://tiles.e2e.test/{z}/{x}/{y}.png'

if [ "${E2E_INFRA:-compose}" = "compose" ]; then
  docker compose up -d --wait postgres valkey mailpit
  docker compose up -d s3
  docker compose up s3-init
fi

echo "e2e: compilando el backend y los proveedores falsos"
go build -o "$WORK/omni" ./cmd/omni
go build -o "$WORK/fakemeta" ./cmd/fakemeta
"$WORK/fakemeta" >"$WORK/fakemeta.log" 2>&1 &
PIDS+=("$!")

# Telegram falso (spec 0021), cuando el canal está en el árbol.
if [ -d cmd/faketelegram ]; then
  export TELEGRAM_ENABLED=true
  export TELEGRAM_API_BASE_URL=http://127.0.0.1:9098
  go build -o "$WORK/faketelegram" ./cmd/faketelegram
  "$WORK/faketelegram" >"$WORK/faketelegram.log" 2>&1 &
  PIDS+=("$!")
fi

# Messenger e Instagram falsos (spec 0051) en 9094.
if [ -d cmd/fakemetachat ]; then
  export MESSENGER_ENABLED=true
  export INSTAGRAM_ENABLED=true
  export META_GRAPH_BASE_URL=http://127.0.0.1:9094
  export INSTAGRAM_GRAPH_BASE_URL=http://127.0.0.1:9094
  go build -o "$WORK/fakemetachat" ./cmd/fakemetachat
  "$WORK/fakemetachat" >"$WORK/fakemetachat.log" 2>&1 &
  PIDS+=("$!")
fi

# Servidor de correo falso (spec 0035): IMAP 1143, SMTP 2525 y su API en 9096. Cada buzón se
# lee cada 15 s, el mínimo, para que el E2E no espere el minuto de siempre.
if [ -d cmd/fakeemail ]; then
  export EMAIL_ALLOW_PRIVATE_NETWORK=true
  export EMAIL_POLL_INTERVAL=15s
  # Spec 0044: the same fake is Google and Microsoft.
  export EMAIL_OAUTH_DEV_URL=http://127.0.0.1:9096
  go build -o "$WORK/fakeemail" ./cmd/fakeemail
  "$WORK/fakeemail" >"$WORK/fakeemail.log" 2>&1 &
  PIDS+=("$!")
fi

# Proveedor de IA falso (spec 0040) en 9095, compatible con OpenAI y Anthropic: el E2E de IA lo
# registra como proveedor, así que la IA puede llamar a una dirección local.
if [ -d cmd/fakeai ]; then
  export AI_ALLOW_PRIVATE_NETWORK=true
  # Spec 0064: the same fake is the company's system of the assistant's external actions.
  export AI_ACTIONS_ALLOW_PRIVATE_NETWORK=true
  go build -o "$WORK/fakeai" ./cmd/fakeai
  "$WORK/fakeai" >"$WORK/fakeai.log" 2>&1 &
  PIDS+=("$!")
fi

# Webhooks salientes (spec 0043): el E2E los manda a un receptor local.
export WEBHOOK_ALLOW_PRIVATE_NETWORK=true

# Proveedor OIDC falso (spec 0022), cuando el inicio de sesión por empresa está en el árbol.
if [ -d cmd/fakeoidc ]; then
  export SSO_ENABLED=true
  export OIDC_ALLOW_PRIVATE_NETWORK=true
  go build -o "$WORK/fakeoidc" ./cmd/fakeoidc
  "$WORK/fakeoidc" >"$WORK/fakeoidc.log" 2>&1 &
  PIDS+=("$!")
fi

"$WORK/omni" migrate up
bash scripts/db/create-app-user.sh
"$WORK/omni" all >"$WORK/omni.log" 2>&1 &
PIDS+=("$!")

for _ in $(seq 1 30); do
  curl -fsS -o /dev/null "http://localhost:${API_PORT}/readyz" 2>/dev/null && break
  sleep 1
done
curl -fsS -o /dev/null "http://localhost:${API_PORT}/readyz" || { echo "e2e: el backend no respondió en /readyz" >&2; exit 1; }

echo "e2e: backend listo, corriendo Playwright"
pnpm -C web e2e "$@"
