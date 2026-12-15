# Salud de las conexiones: cómo probarla en local

> Estado en omni: spec 0023. Encendida por defecto (`HEALTH_CHECKS_ENABLED=true`).
> Sirve para WhatsApp Cloud API y Telegram. El simulador no tiene proveedor, así que no se comprueba.

Omni pregunta a cada canal cada 6 horas si la conexión sigue bien: credenciales, a dónde apunta el webhook, calidad y estado del número. Con eso y con los recibos de webhooks calcula un estado (**Funciona**, **Con avisos**, **Con problemas** o **Sin comprobar**) y avisa una sola vez cuando cambia: en la app siempre, y por email a los administradores solo al pasar a *Con problemas* y al recuperarse.

Dónde verlo en omni:
- **Ajustes → Bandejas**: columna **Salud** con el estado de cada bandeja.
- **Bandeja → Salud** (solo administradores): estado, motivos, lo que dice el canal, recibos, **Comprobar ahora** y el **aviso de silencio**.
- **Bandeja → Conexión**: **Cambiar URL** del webhook.
- Si la bandeja tiene problemas, un aviso rojo arriba de la bandeja, también para agentes.

## Paso 0 · Probar con los canales falsos

Necesitas el worker corriendo (`make dev` lo arranca) y Mailpit para ver los emails (http://localhost:8025, viene con `make infra-up`).

### Con Telegram falso

1. En `.env`: `TELEGRAM_ENABLED=true` y `TELEGRAM_API_BASE_URL=http://127.0.0.1:9098`. En otra terminal: `make telegram-fake`.
2. Crea una bandeja de Telegram con el token que imprime el fake ([TELEGRAM.md](TELEGRAM.md), paso 0).
3. **Bandeja → Salud → Comprobar ahora**. En unos segundos: **Funciona**, y en «Lo que dice el canal» el webhook **Apunta a Omni**. Si lo pulsas otra vez antes de un minuto, te pide esperar.
4. Simula que alguien movió el webhook a otro sitio y comprueba de nuevo (pasado un minuto):
   ```bash
   curl -X POST localhost:9098/_fake/webhook -d '{"moved":true}'
   ```
   Estado **Con problemas**, motivo «El webhook del canal ya no apunta a Omni», aviso rojo en la bandeja y un email en Mailpit. Para arreglarlo: **Conexión → Cambiar URL**, que registra el webhook de nuevo en Telegram. Al comprobar de nuevo vuelve a **Funciona** y llega un segundo email de recuperación.
5. Errores de entrega de Telegram hacia omni: `curl -X POST localhost:9098/_fake/webhook -d '{"errors":true}'` → **Con avisos**. Se quita con `'{"errors":false}'`.
6. Token revocado: `curl -X POST localhost:9098/_fake/token -d '{"ok":false}'` → **Con problemas**, «El canal rechazó las credenciales». Se quita con `'{"ok":true}'`.

### Con WhatsApp falso

1. `make whatsapp-fake` y la bandeja de WhatsApp de [WHATSAPP_CLOUD_API.md](WHATSAPP_CLOUD_API.md), paso 0.
2. Cambia lo que responde Meta y pulsa **Comprobar ahora**:
   ```bash
   curl -X POST localhost:9099/_fake/health -d '{"quality":"RED"}'                # Con avisos: calidad baja
   curl -X POST localhost:9099/_fake/health -d '{"status":"RESTRICTED"}'          # Con problemas: número restringido
   curl -X POST localhost:9099/_fake/health -d '{"token_expires_in_hours":48}'    # Con avisos: el token vence pronto
   curl -X POST localhost:9099/_fake/token -d '{"ok":false}'                      # Con problemas: credenciales rechazadas
   ```

### Aviso de silencio

En **Salud → Aviso de silencio** pon, por ejemplo, `1`. Si en una hora no entra ningún mensaje, la bandeja pasa a **Con avisos** en la siguiente evaluación (cada 50 minutos, o al pulsar **Comprobar ahora**) con el motivo «No llega ningún mensaje…». Con `0` o vacío el aviso queda apagado (es lo normal: muchas bandejas pasan horas sin mensajes).

### Cambiar la URL del webhook

**Conexión → Cambiar URL → Sí, cambiar.** Omni genera una URL nueva. La anterior sigue funcionando 24 horas o hasta que entre el primer mensaje por la nueva, para no perder nada mientras cambias el canal.
- Telegram: omni registra la URL nueva por ti. Prueba con `curl -X POST localhost:9098/_fake/inbound -d '{"from":5550001,"name":"Beto","text":"Hola"}'`: el mensaje llega igual.
- WhatsApp: cambia también el token de verificación. Pega la URL y el token nuevos en **Meta → WhatsApp → Configuración → Webhook**.

### Re-cifrado de credenciales

Si cambias la clave de cifrado, las credenciales guardadas con la vieja se vuelven a cifrar solas al arrancar y cada 24 horas:
1. Genera una clave: `openssl rand -base64 32`.
2. En `.env` pon la nueva **primero** y deja la vieja detrás: `SECRETS_ENCRYPTION_KEYS=2:<nueva>,1:<vieja>`.
3. Reinicia `make dev`. Al terminar el trabajo `integrations.reencrypt_credentials`, todo queda cifrado con la clave 2 (también los secretos de SSO). Recién entonces puedes quitar la vieja.

## Qué mirar si algo no cuadra

- **Sigue en «Sin comprobar»**: el worker no está corriendo, o la bandeja está desconectada.
- **No llegan emails**: mira Mailpit y que el usuario sea administrador de la empresa. Solo se manda email al pasar a *Con problemas* y al recuperarse, no por cada comprobación.
- **Con `HEALTH_CHECKS_ENABLED=false`** no hay comprobaciones periódicas, pero **Comprobar ahora**, la rotación y el re-cifrado siguen funcionando.
