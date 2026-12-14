#!/usr/bin/env bash
# Utilidades de desarrollo para un bot real de Telegram. Guía: docs/guides/channels/TELEGRAM.md
#   bash scripts/channels/telegram.sh me              # comprueba el token (getMe)
#   bash scripts/channels/telegram.sh webhook-info    # el webhook que Omni registró y el último error de entrega
# Omni registra el webhook solo al crear la bandeja (o con "Registrar de nuevo"); no lo
# registres a mano, porque cambiarías la URL y el secreto que Omni espera.
. "$(dirname "$0")/_env.sh"
require TELEGRAM_BOT_TOKEN
api="https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}"
call() { curl -fsS "$@" | (command -v jq >/dev/null && jq . || cat); }

case "${1:-}" in
  me) call "$api/getMe" ;;
  webhook-info) call "$api/getWebhookInfo" ;;
  *) sed -n '2,6p' "$0"; exit 1 ;;
esac
