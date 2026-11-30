# Telegram: configuración paso a paso

> Coste: **gratis**. Tiempo: ~10 minutos. Solo necesitas la app de Telegram.
> Estado en omni: desactivado por defecto (`TELEGRAM_ENABLED=false`). Es el canal real más rápido de probar: sin verificación de empresa, sin plantillas, sin ventana de 24 h.
> Fuente de verdad: https://core.telegram.org/bots/api (verifica antes de implementar; consulta del 2026-11-30).

## 1. Crear el bot con BotFather

1. En Telegram busca **@BotFather** (con la marca azul de verificado) y abre el chat.
2. Envía `/newbot`.
3. Nombre visible: p. ej. `Omni Dev`.
4. Usuario del bot: debe terminar en `bot`, p. ej. `omni_diego_dev_bot`.
5. BotFather responde con un **token** del estilo `123456789:AA...`. Es una contraseña: quien lo tenga controla el bot.
6. Pégalo en tu `.env` (nunca en un archivo versionado):
   ```bash
   TELEGRAM_BOT_TOKEN=123456789:AA...
   ```
7. Comprueba: `bash scripts/channels/telegram.sh me` → debe devolver `"ok": true` y el nombre del bot.

Ajustes útiles en BotFather:
- `/setdescription`, `/setabouttext`, `/setuserpic`: lo que ve el cliente antes de escribir.
- `/setprivacy` → *Enable* (por defecto): en grupos el bot solo recibe comandos y menciones. Para atención al cliente usaremos chats privados.
- `/revoke`: si el token se filtra, genera otro.

Crea **dos bots** (`..._dev_bot` y más adelante `..._staging_bot`): un token solo puede tener un webhook a la vez.

## 2. Probar sin backend (modo polling)

Antes de que exista el adaptador, puedes ver el formato real de los mensajes:
1. Abre `https://t.me/<usuario_del_bot>` y pulsa **Iniciar** (`/start`). Un bot **no puede escribir primero** a un usuario: siempre empieza el cliente.
2. Escribe "hola".
3. `bash scripts/channels/telegram.sh updates` → verás el JSON del `update` (con `update_id`, `message.chat.id`, `message.from`, `message.text`).

Guarda ejemplos **saneados** (sin nombres ni ids reales) como fixtures cuando implementes el canal.

## 3. Webhook hacia tu máquina

Telegram exige HTTPS público (puertos 443, 80, 88 u 8443). En local se usa un túnel:

```bash
make tunnel                  # imprime https://<algo>.trycloudflare.com (cambia en cada ejecución)
# copia la URL en .env → PUBLIC_BASE_URL=https://<algo>.trycloudflare.com
make telegram-webhook        # setWebhook a $PUBLIC_BASE_URL/webhooks/telegram con secret_token
bash scripts/channels/telegram.sh webhook-info   # last_error_message te dice por qué falla
```

- `TELEGRAM_WEBHOOK_SECRET` lo genera `make bootstrap`. Telegram lo envía en la cabecera `X-Telegram-Bot-Api-Secret-Token` de cada petición; el backend debe compararlo en tiempo constante y rechazar (401) si no coincide.
- Con webhook activo, `getUpdates` deja de funcionar. Para volver al modo polling: `bash scripts/channels/telegram.sh delete-webhook`.
- Si tu backend no responde 2xx, Telegram reintenta y guarda los updates pendientes hasta 24 h (`pending_update_count` en `webhook-info`).

## 4. Qué debe cumplir el adaptador (resumen para la spec)

| Tema | Regla |
|---|---|
| Verificación | Cabecera `X-Telegram-Bot-Api-Secret-Token` = `TELEGRAM_WEBHOOK_SECRET` (por conexión de canal, cifrado en BD en producción) |
| Idempotencia | `update_id` es único por bot → `provider_event_id` en `webhook_receipts` con unique + `ON CONFLICT DO NOTHING`. Mensaje: `(chat.id, message_id)` |
| Respuesta | 200 inmediato tras guardar el recibo y encolar con River; procesar después |
| Identidad del contacto | `from.id` (estable); `username` y nombre pueden cambiar |
| Envío | `sendMessage`, `sendPhoto`, `sendDocument`…; `chat_id` = `from.id` en chats privados |
| Límites | Telegram recomienda no más de ~1 mensaje/s por chat y ~30 mensajes/s en total por bot (error 429 con `retry_after`): respetar `retry_after` en los reintentos |
| Edición | Llegan como `edited_message`; reflejarlo en el timeline |
| Coste | Gratis |
| Logs | Nunca registrar el token (va en la URL de la API) ni el texto de los mensajes |

Siguiente paso cuando llegue la Fase 3: `/new-channel telegram`.
