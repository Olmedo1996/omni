# Telegram: configuración paso a paso

> Coste: **gratis**. Tiempo: ~10 minutos con un bot real, 2 minutos con el Telegram falso.
> Estado en omni: spec 0021. Desactivado por defecto (`TELEGRAM_ENABLED=false`).
> Fuente de verdad: https://core.telegram.org/bots/api (Bot API, consulta del 2026-12-14).

Omni solo te pide el **token del bot**. Todo lo demás lo hace solo: comprueba el token con `getMe`, guarda el `@usuario` y el nombre del bot, genera un secreto propio para el webhook y lo **registra en Telegram** (`setWebhook`) justo después de crear la bandeja. No hay nada que pegar en Telegram.

## Paso 0 · Probar sin bot real (Telegram falso)

Sirve para ver todo el flujo en local en dos minutos, sin túnel ni cuenta.

1. En `.env`: `TELEGRAM_ENABLED=true` y `TELEGRAM_API_BASE_URL=http://127.0.0.1:9098`.
2. En una terminal: `make telegram-fake`. Imprime el token del bot falso (`7000000001:devfake…`, bot `@omni_dev_bot`).
3. En otra: `make dev`.
4. En omni: **Ajustes → Bandejas → Nueva → Telegram**, pega el token, ponle nombre y márcate como miembro.
5. Pestaña **Conexión**: verás `@omni_dev_bot` y «Registrada el … Los mensajes llegan solos».
6. Simula que un cliente escribe:
   ```bash
   curl -X POST localhost:9098/_fake/inbound -d '{"from":5550001,"name":"Beto Ruiz","text":"Hola"}'
   curl -X POST localhost:9098/_fake/inbound -d '{"from":5550001,"photo":true}'   # una foto: tarjeta «Imagen»
   ```
   La conversación aparece en la bandeja en tiempo real.
7. Contesta desde omni y mira lo que «recibió» Telegram: `curl localhost:9098/_fake/sent`.
8. Simula que revocas el token en BotFather: `curl -X POST localhost:9098/_fake/token -d '{"ok":false}'`. El siguiente envío falla y la pestaña Conexión pide un token nuevo. Vuelve a aceptarlo con `-d '{"ok":true}'` y pégalo en **Conexión → Actualizar credenciales**: omni registra el webhook de nuevo.

## Paso 1 · Crear el bot con BotFather (bot real)

1. En Telegram busca **@BotFather** (con la marca azul de verificado) y abre el chat.
2. Envía `/newbot`.
3. Nombre visible: por ejemplo `Acme Soporte`. Es lo que ve el cliente.
4. Usuario del bot: tiene que terminar en `bot`, por ejemplo `acme_soporte_bot`.
5. BotFather responde con un **token** del estilo `123456789:AA…`. Es una contraseña: quien lo tenga controla el bot. No lo pegues en ningún archivo versionado.

Ajustes útiles en BotFather (opcionales):
- `/setdescription`, `/setabouttext`, `/setuserpic`: lo que ve el cliente antes de escribir.
- `/setprivacy`: déjalo en *Enable*. Omni solo atiende chats privados; los grupos se ignoran.
- `/revoke`: si el token se filtra, genera otro y pégalo en omni (Conexión → Actualizar credenciales).

Un bot solo puede tener **un webhook a la vez**: usa un bot distinto para cada entorno (`…_dev_bot`, `…_staging_bot`, el de producción) y no conectes el mismo bot en dos omni.

## Paso 2 · URL pública (solo en local)

Telegram solo entrega a URLs `https` públicas (puertos 443, 80, 88 u 8443). En producción omni usa su dominio. En local:

1. `make tunnel` y deja la terminal abierta: imprime `https://<algo>.trycloudflare.com`.
2. En `.env`: `PUBLIC_BASE_URL=https://<algo>.trycloudflare.com` (sin barra final), `TELEGRAM_ENABLED=true` y `TELEGRAM_API_BASE_URL=` vacío.
3. Reinicia `make dev`.

`PUBLIC_BASE_URL` es la base de las URLs de webhook de **todos** los canales; si no está, omni usa `APP_PUBLIC_URL`. Sin túnel, Telegram rechaza la URL: la bandeja se crea igual y la pestaña Conexión dice «El canal no acepta la URL pública de Omni» con el botón **Registrar de nuevo**.

La URL del túnel gratuito cambia en cada ejecución. Cuando cambie: actualiza `PUBLIC_BASE_URL`, reinicia y pulsa **Registrar de nuevo** en cada bandeja de Telegram.

## Paso 3 · Conectar el bot en omni

1. **Ajustes → Bandejas → Nueva → Telegram**.
2. Pega el token en **Token del bot**. Omni lo comprueba con Telegram antes de guardar (si está mal: «El canal rechazó las credenciales»).
3. Nombre de la bandeja, ajustes y miembros (solo los miembros pueden tomar sus conversaciones).
4. Pestaña **Conexión**: el bot (`@usuario`, enlace a `t.me/<usuario>`), su nombre, la URL del webhook (no hace falta pegarla en ningún sitio) y el estado del registro.
5. Abre `t.me/<usuario>`, pulsa **Iniciar** y escribe. Un bot **no puede escribir primero**: siempre empieza el cliente.
6. Contesta desde omni. El mensaje queda «Enviado»: Telegram no avisa a los bots de entregado ni leído.

Si el envío falla:
- «No se pudo entregar: el cliente bloqueó el bot…»: el cliente bloqueó el bot o borró su cuenta.
- Aviso «El canal rechazó el token» en la bandeja: revocaste el token en BotFather. Pega el nuevo en **Conexión → Actualizar credenciales**; omni vuelve a registrar el webhook y los mensajes vuelven a salir.

Diagnóstico con un bot real (opcional, con `TELEGRAM_BOT_TOKEN` en `.env`; omni no lo lee):
```bash
bash scripts/channels/telegram.sh me             # el token sirve
bash scripts/channels/telegram.sh webhook-info   # URL registrada, pendientes y último error de entrega
```
No registres el webhook a mano: cambiarías la URL y el secreto que omni espera. Usa **Registrar de nuevo**.

## Qué hace omni (resumen de la spec 0021)

| Tema | Regla |
|---|---|
| Verificación | Cabecera `X-Telegram-Bot-Api-Secret-Token` con un secreto aleatorio por bandeja, comparado en tiempo constante. Distinta o ausente: `401` sin guardar nada |
| Registro | `setWebhook` después de guardar (crear, reconectar, cambiar token, «Registrar de nuevo»), nunca dentro de una transacción. `allowed_updates=["message"]` |
| Idempotencia | Mensaje: `<chat.id>:<message_id>`; no se usa `update_id` (Telegram lo reinicia) |
| Entrantes | Solo chats privados. Texto, y media como tarjeta con su pie hasta la spec de adjuntos |
| Salientes | Texto plano de 1 a 4096 caracteres, sin vista previa de enlaces |
| Errores | `429`/`5xx`/red antes de enviar: reintento. Tiempo agotado tras enviar: «Entrega incierta». `401`/`404`: token inválido. `403`: bloqueado. `400`: chat no encontrado o petición inválida |
| Logs | Nunca el token (va en la URL de la API), el secreto ni el texto de los mensajes |
| Fuera de esta spec | Ediciones, respuestas citadas y reacciones (spec de mensajería enriquecida), grupos, Telegram Business, formato enriquecido |
