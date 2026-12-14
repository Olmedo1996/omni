# Matriz de capacidades por canal

> Se rellena al investigar cada proveedor con su documentación oficial. Indicar versión de API y fecha de verificación.

| Capacidad | simulator | whatsapp | telegram | webchat | email |
|---|---|---|---|---|---|
| Entrada texto | ✅ | ✅ | ✅ solo chats privados | | |
| Entrada media | ✅ | Meta ✅ · 0020: tarjeta con texto, sin descarga | Bot API ✅ · 0021: tarjeta con pie o texto, sin descarga | | |
| Salida texto | ✅ | ✅ 1–4096 caracteres, solo con la ventana abierta | ✅ 1–4096 caracteres, texto plano, sin vista previa de enlaces | | |
| Salida media | ✅ | Meta ✅ · 0020: no (spec de adjuntos) | Bot API ✅ · 0021: no (spec de adjuntos) | | |
| Plantillas | n/a | ✅ aprobadas en WhatsApp Manager · 0020: solo variables de cuerpo (`{{1}}` o con nombre), catálogo paginado con caché de 5 min | n/a | | |
| Ventana de atención | n/a | 24 h desde el último mensaje del cliente al número | No hay; el cliente escribe primero (un bot no puede iniciar) | | |
| Confirmación de entrega | ✅ | ✅ `sent`, `delivered`, `failed` por webhook | No: queda `sent` al aceptarlo Telegram | | |
| Confirmación de lectura | ✅ | ✅ `read` del cliente · marcar leído hacia el cliente: no en 0020 | No (la Bot API no la da a los bots) | | |
| Reacciones | ✅ | Meta ✅ · 0020: se descartan con métrica | Bot API ✅ (`message_reaction`) · 0021: no se piden | | |
| Edición / borrado | ✅ | Sin verificar en la doc. de Meta; 0020: no | Edición ✅ (`edited_message`) · 0021: no se piden; borrado: no llega a los bots | | |
| Hilos | n/a | Respuesta citada (`context`) · 0020: no | Respuesta citada (`reply_to_message`) · 0021: no | | |
| Verificación de webhook | HMAC | `GET` con `hub.verify_token` (el token de la URL) + HMAC-SHA256 `X-Hub-Signature-256` con el App Secret, obligatorio | Cabecera `X-Telegram-Bot-Api-Secret-Token` con secreto por bandeja; omni registra el webhook (`setWebhook`) | | |
| Idempotencia de envío | ✅ | No hay clave de Meta: tiempo agotado tras enviar → `unknown` | No hay clave: tiempo agotado tras enviar → `unknown` | | |
| Rate limits | configurable | Por número (`130429`, `131056`) y límite de mensajería del número | ~1 msg/s por chat, ~30 msg/s por bot; `429` con `retry_after` | | |
| Credenciales caducadas | n/a | Código `190` → bandeja con «Token inválido»; se cambian sin tocar la URL del webhook | Token revocado (`401`/`404`) → «Token inválido»; al cambiarlo se registra el webhook de nuevo | | |
| Versión de API / fecha | v1 (propia) · 2026-12-13 | `v24.0` (`WHATSAPP_GRAPH_API_VERSION`) · 2026-12-14 | Bot API (sin versión en la URL) · 2026-12-14 | | |
