#!/usr/bin/env bash
# Stop: notificación de escritorio cuando Claude termina (macOS / Linux). Opcional.
cat >/dev/null
if command -v osascript >/dev/null; then
  osascript -e 'display notification "Claude ha terminado" with title "omni"'
elif command -v notify-send >/dev/null; then
  notify-send "omni" "Claude ha terminado"
fi
exit 0
