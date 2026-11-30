#!/usr/bin/env bash
# Utilidades de desarrollo para WhatsApp Cloud API. Guía: docs/guides/channels/WHATSAPP_CLOUD_API.md
#   bash scripts/channels/whatsapp.sh phone           # datos del número (comprueba token y PHONE_NUMBER_ID)
#   bash scripts/channels/whatsapp.sh templates       # plantillas de la cuenta y su estado
#   bash scripts/channels/whatsapp.sh hello           # envía la plantilla hello_world a WHATSAPP_TEST_RECIPIENT
#   bash scripts/channels/whatsapp.sh text "hola"     # texto libre (solo con la ventana de 24 h abierta)
. "$(dirname "$0")/_env.sh"
require WHATSAPP_ACCESS_TOKEN WHATSAPP_PHONE_NUMBER_ID
graph="https://graph.facebook.com/${WHATSAPP_GRAPH_API_VERSION:-v24.0}"
auth=(-H "Authorization: Bearer ${WHATSAPP_ACCESS_TOKEN}")
call() { curl -sS "${auth[@]}" "$@" | (command -v jq >/dev/null && jq . || cat); }

case "${1:-}" in
  phone) call "$graph/${WHATSAPP_PHONE_NUMBER_ID}?fields=display_phone_number,verified_name,quality_rating" ;;
  templates)
    require WHATSAPP_BUSINESS_ACCOUNT_ID
    call "$graph/${WHATSAPP_BUSINESS_ACCOUNT_ID}/message_templates?fields=name,status,category,language" ;;
  hello)
    require WHATSAPP_TEST_RECIPIENT
    call -X POST "$graph/${WHATSAPP_PHONE_NUMBER_ID}/messages" -H 'Content-Type: application/json' \
      -d "{\"messaging_product\":\"whatsapp\",\"to\":\"${WHATSAPP_TEST_RECIPIENT}\",\"type\":\"template\",\"template\":{\"name\":\"hello_world\",\"language\":{\"code\":\"en_US\"}}}" ;;
  text)
    require WHATSAPP_TEST_RECIPIENT
    body="${2:?uso: whatsapp.sh text \"mensaje\"}"
    payload="$(jq -n --arg to "$WHATSAPP_TEST_RECIPIENT" --arg b "$body" '{messaging_product:"whatsapp",to:$to,type:"text",text:{body:$b}}')"
    call -X POST "$graph/${WHATSAPP_PHONE_NUMBER_ID}/messages" -H 'Content-Type: application/json' -d "$payload" ;;
  *) sed -n '2,7p' "$0"; exit 1 ;;
esac
