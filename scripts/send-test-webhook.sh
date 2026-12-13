#!/usr/bin/env bash
# Sends one signed message to the webhook URL of a `simulator` inbox (local testing only).
# Usage: scripts/send-test-webhook.sh <webhook_url> <signing_secret> [contact] [text]
# The URL is the one shown in Ajustes → Bandejas → (bandeja) → Conexión.
set -euo pipefail

url="${1:?webhook url}"
secret="${2:?signing secret}"
contact="${3:-cliente-demo}"
text="${4:-Hola, necesito ayuda}"

id="ev-$(date +%s%N)"
now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
body="$(printf '{"events":[{"event_id":"%s","kind":"message","contact_ref":"%s","message_id":"m-%s","text":"%s","occurred_at":"%s"}]}' \
  "$id" "$contact" "$id" "$text" "$now")"
# v1=hex(HMAC-SHA256(secret, "<timestamp>.<body>")): the same scheme of channels.Sign.
sig="v1=$(printf '%s.%s' "$now" "$body" | openssl dgst -sha256 -hmac "$secret" -hex | sed 's/^.* //')"

curl -sS -o /dev/null -w 'HTTP %{http_code}\n' -X POST "$url" \
  -H 'Content-Type: application/json' \
  -H "X-Omni-Timestamp: $now" -H "X-Omni-Signature: $sig" \
  --data "$body"
