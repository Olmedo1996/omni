#!/usr/bin/env bash
# Utilidades de desarrollo para el bot de Telegram. Guía: docs/guides/channels/TELEGRAM.md
#   bash scripts/channels/telegram.sh me              # comprueba el token (getMe)
#   bash scripts/channels/telegram.sh set-webhook     # registra $PUBLIC_BASE_URL/webhooks/telegram con secret_token
#   bash scripts/channels/telegram.sh webhook-info    # estado del webhook y último error
#   bash scripts/channels/telegram.sh delete-webhook  # vuelve a modo sin webhook (útil para getUpdates)
#   bash scripts/channels/telegram.sh updates         # últimos updates pendientes (solo sin webhook)
. "$(dirname "$0")/_env.sh"
require TELEGRAM_BOT_TOKEN
api="https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}"
call() { curl -fsS "$@" | (command -v jq >/dev/null && jq . || cat); }

case "${1:-}" in
  me) call "$api/getMe" ;;
  set-webhook)
    require PUBLIC_BASE_URL TELEGRAM_WEBHOOK_SECRET
    call -X POST "$api/setWebhook" \
      --data-urlencode "url=${PUBLIC_BASE_URL%/}/webhooks/telegram" \
      --data-urlencode "secret_token=${TELEGRAM_WEBHOOK_SECRET}" \
      --data-urlencode 'allowed_updates=["message","edited_message","callback_query"]' \
      --data-urlencode "drop_pending_updates=true" ;;
  webhook-info) call "$api/getWebhookInfo" ;;
  delete-webhook) call -X POST "$api/deleteWebhook" ;;
  updates) call "$api/getUpdates?limit=5" ;;
  *) sed -n '2,8p' "$0"; exit 1 ;;
esac
