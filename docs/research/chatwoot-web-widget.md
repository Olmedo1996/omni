# Chatwoot: widget web de chat en vivo (comportamiento)

> Leído en Chatwoot v4.20.3 (solo comportamiento, nada de `enterprise/`, nada de código copiado). Fecha: 2026-12-17. Para la spec [0028](../../specs/0028-web-widget/spec.md). Complementa [chatwoot-features.md](chatwoot-features.md) §2.6.1 (W1–W12) y [chatwoot-issues.md](chatwoot-issues.md) (#11804, #11162).

## 1. Piezas

- **Canal** `channel_web_widgets`, uno por inbox (`app/models/channel/web_widget.rb:6-18 @v4.20.3`): URL del sitio (obligatoria), color, título y subtítulo de bienvenida, tiempo de respuesta (`in_a_few_minutes`, `in_a_few_hours`, `in_a_day`, `:58`), formulario previo, continuidad por email, HMAC obligatorio, dominios permitidos y marcas (`:50-55`): adjuntos, selector de emojis, finalizar conversación, avatar del inbox para el bot, permitir WebView móvil. Las tres primeras vienen activas (valor 7).
- **Dos tokens por widget** (`:47-48`): `website_token`, público, va en el código que se pega en el sitio; `hmac_token`, secreto, firma la identidad. Se guarda en claro.
- **Código para pegar** (`:64-80`): un `<script>` que carga `/packs/js/sdk.js` del servidor de Chatwoot y llama a `chatwootSDK.run({websiteToken, baseUrl})`.
- **SDK** en el sitio del cliente (`app/javascript/entrypoints/sdk.js:61-220 @v4.20.3`): dibuja la burbuja y un iframe con la app del widget, y expone `window.$chatwoot` con `toggle`, `toggleBubbleVisibility`, `popoutChatWindow`, `setUser`, `setCustomAttributes`, `deleteCustomAttribute`, `setConversationCustomAttributes`, `setLabel`, `removeLabel`, `setLocale`, `setColorScheme` y `reset`. Ajustes previos en `window.chatwootSettings` (posición, tipo de burbuja, modo oscuro, textos).
- **App del widget** (Vue, `app/javascript/widget/`): inicio con disponibilidad, formulario previo, mensajes, campañas y artículos de ayuda.

## 2. Sesión del visitante

- La primera carga crea un contacto anónimo y su `contact_inbox`, y devuelve un JWT con `source_id` e `inbox_id` (`app/controllers/api/v1/widget/configs_controller.rb @v4.20.3`; `app/services/widget/token_service.rb:2 @v4.20.3`: caduca a los **180 días**).
- El SDK guarda ese JWT en la cookie `cw_conversation` **del dominio del sitio** (`app/javascript/sdk/IFrameHelper.js:39-43 @v4.20.3`, `SameSite=Lax`, 365 días) y lo pasa al iframe en la URL (`:63-66`). Así sobrevive al particionado de almacenamiento de terceros. La cookie la escribe JavaScript, así que cualquier script del sitio la puede leer.
- Cada llamada a `api/v1/widget/*` lleva el `website_token` y el JWT en `X-Auth-Token` (`app/controllers/concerns/website_token_helper.rb @v4.20.3`). Si la cuenta está suspendida responde 401.
- `reset()` borra las cookies y crea otro visitante (`sdk.js:195-210`).
- Los bots (user agent de crawler) reciben 204 y no crean contacto (`app/controllers/widgets_controller.rb:66-72 @v4.20.3`).

## 3. Identidad (HMAC)

- `setUser(identifier, {name, email, avatar_url, phone_number, identifier_hash, …})` (`sdk.js:112-137`). El sitio calcula `identifier_hash = HMAC-SHA256(hmac_token, identifier)` en hexadecimal en su servidor (`app/services/contact_identity/strategies/hmac_strategy.rb @v4.20.3`), y Chatwoot lo compara en tiempo constante.
- Con hash válido el `contact_inbox` queda `hmac_verified`, y la conversación del visitante se busca entre todas las del contacto en ese inbox, también las abiertas desde otro navegador (`app/controllers/api/v1/widget/base_controller.rb:10-17 @v4.20.3`).
- Si el visitante ya tenía otro `identifier`, se crea otro visitante (`contacts_controller.rb:47-49 @v4.20.3`). Si era anónimo, la acción de identificar lo une al contacto existente con ese identificador.
- Con «HMAC obligatorio», identificarse sin hash válido da 401 (`contacts_controller.rb:61-74`), pero las actualizaciones anónimas del formulario previo siguen permitidas (`:55-59`).
- El SDK evita repetir `setUser` guardando un hash FNV del usuario en la cookie `cw_user_<token>` (`app/javascript/sdk/cookieHelpers.js @v4.20.3`).

## 4. Conversación y mensajes

- La conversación se crea **con el primer mensaje** del visitante, en la misma transacción que actualiza el contacto con los datos del formulario previo (`conversations_controller.rb:9-17 @v4.20.3`). Guarda idioma, navegador, sistema, URL de origen y hora de inicio (`base_controller.rb:31-44`).
- Enviar un mensaje sin conversación activa también la crea (`messages_controller.rb:64-69`), fuera de una transacción con el mensaje (origen de #11804).
- El visitante solo ve la **última** conversación (`base_controller.rb:20-22`).
- Escribir en una conversación resuelta está permitido salvo que el inbox lo prohíba (`allow_messages_after_resolved`, `messages_controller.rb:50-56`), y se valida en el servidor.
- `echo_id` del cliente viaja con el mensaje para casar el envío optimista.
- Las notas internas no llegan al visitante (`filter_internal_messages`).
- **Finalizar conversación**: el visitante la resuelve si la marca está activa (`conversations_controller.rb:58-66`).
- **Visto**: `update_last_seen` guarda `contact_last_seen_at` y encola un job que marca como leídos los mensajes salientes (`:29-36`).
- **Escribiendo**: el visitante avisa con `toggle_typing` on/off (`:47-56`); el aviso del agente llega al visitante por el mismo canal de tiempo real, y nunca las notas privadas (`app/listeners/action_cable_listener.rb:172-198 @v4.20.3`).
- **Transcripción por email** (`:38-45`): solo si el contacto tiene email y la cuenta lo permite, con límite de envíos.

## 5. Formulario previo y email

- Campos por defecto (`web_widget.rb:85-99`): email (obligatorio), nombre y teléfono, todos desactivados hasta que el admin los activa. Admite campos de atributos personalizados con tipo, valores, obligatorio y expresión regular con texto de ayuda.
- Si el contacto no dejó email, después de su primer mensaje el bot pide el email con una tarjeta (`app/services/message_templates/hook_execution_service.rb:21,56-66 @v4.20.3`), una sola vez por conversación. Al contestarla se actualiza el contacto (`messages_controller.rb:17-27`).
- **Continuidad por email** (activa por defecto en la tabla): «Conversations will continue over email if the contact email address is available» (`app/javascript/dashboard/i18n/locale/en/inboxMgmt.json:1296-1298 @v4.20.3`). El panel dice que es de pago y quien la aplica no se leyó.

## 6. Dominios permitidos

- Solo se aplican al **HTML del iframe** como `Content-Security-Policy: frame-ancestors` (`widgets_controller.rb:88-98`). Sin dominios, cualquier sitio puede incrustarlo.
- La API `api/v1/widget/*` **no** comprueba el origen: con el `website_token` público cualquiera puede crear visitantes y mensajes desde cualquier página o script.
- Con «permitir WebView móvil», un origen vacío, `null` o `file://` se salta la comprobación (`:100-106`).

## 7. Disponibilidad

- `inbox_members` devuelve nombre, avatar y estado de cada miembro del inbox (`app/views/api/v1/widget/inbox_members/index.json.jbuilder @v4.20.3`), sin autenticar al visitante.
- El widget muestra «en línea» si algún miembro está conectado, o si hay horario laboral y estamos dentro (`app/javascript/widget/components/Availability/AvailabilityContainer.vue:56 @v4.20.3`). Fuera de línea muestra el tiempo de respuesta configurado.
- Saludo automático y mensaje fuera de horario son ajustes del inbox (`hook_execution_service.rb:18-48`), no del widget.

## 8. Tiempo real

- El visitante se suscribe a ActionCable con el `pubsub_token` de su `contact_inbox` (`app/channels/room_channel.rb:52-58 @v4.20.3`). Recibe mensajes, cambios de estado y "escribiendo" de su conversación.

## 9. Comunicación sitio ↔ iframe

- `postMessage` con destino `'*'` en los dos sentidos (`IFrameHelper.js:93-98`; `app/javascript/widget/helpers/utils.js:8-13 @v4.20.3`), y ninguno de los dos lados comprueba `event.origin` (`IFrameHelper.js:100-111`; `app/javascript/widget/App.vue:272-276 @v4.20.3`). Solo se filtra por el prefijo `chatwoot-widget:`.

## 10. Qué tomamos y qué mejoramos

| Tema | Chatwoot | omni |
|---|---|---|
| Secreto HMAC | en claro en la tabla | cifrado como el resto de credenciales, con rotación con gracia (spec 0023) |
| Fórmula HMAC | HMAC-SHA256 hex del identificador | la misma, así el código del sitio sirve para los dos |
| Token del visitante | JWT de 180 días, sin revocar | token opaco, solo su hash en BD, caduca y se revoca con `reset()` |
| Dominios permitidos | solo `frame-ancestors` | `frame-ancestors` **y** comprobación de `Origin` en la API |
| `postMessage` | `'*'` sin validar origen | destino y origen exactos en los dos lados |
| Conversación + mensaje | dos caminos, uno sin transacción (#11804) | un solo camino, misma transacción, idempotente por `client_message_id` |
| Abuso | sin límites propios en la API pública | límites por IP, por visitante y por widget |
| Disponibilidad | miembros con nombre, avatar y estado, sin autenticar | solo nombre y avatar de quien atiende, y "en línea" global (W7) |
