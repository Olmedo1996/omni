# Matriz de capacidades por canal

> Se rellena al investigar cada proveedor con su documentación oficial. Indicar versión de API y fecha de verificación.

| Capacidad | simulator | whatsapp | telegram | webchat | email |
|---|---|---|---|---|---|
| Entrada texto | ✅ | ✅ | | | |
| Entrada media | ✅ | Meta ✅ · 0020: tarjeta con texto, sin descarga | | | |
| Salida texto | ✅ | ✅ 1–4096 caracteres, solo con la ventana abierta | | | |
| Salida media | ✅ | Meta ✅ · 0020: no (spec de adjuntos) | | | |
| Plantillas | n/a | ✅ aprobadas en WhatsApp Manager · 0020: solo variables de cuerpo (`{{1}}` o con nombre), catálogo paginado con caché de 5 min | | | |
| Ventana de atención | n/a | 24 h desde el último mensaje del cliente al número | | | |
| Confirmación de entrega | ✅ | ✅ `sent`, `delivered`, `failed` por webhook | | | |
| Confirmación de lectura | ✅ | ✅ `read` del cliente · marcar leído hacia el cliente: no en 0020 | | | |
| Reacciones | ✅ | Meta ✅ · 0020: se descartan con métrica | | | |
| Edición / borrado | ✅ | Sin verificar en la doc. de Meta; 0020: no | | | |
| Hilos | n/a | Respuesta citada (`context`) · 0020: no | | | |
| Verificación de webhook | HMAC | `GET` con `hub.verify_token` (el token de la URL) + HMAC-SHA256 `X-Hub-Signature-256` con el App Secret, obligatorio | | | |
| Idempotencia de envío | ✅ | No hay clave de Meta: tiempo agotado tras enviar → `unknown` | | | |
| Rate limits | configurable | Por número (`130429`, `131056`) y límite de mensajería del número | | | |
| Credenciales caducadas | n/a | Código `190` → bandeja con «Token inválido»; se cambian sin tocar la URL del webhook | | | |
| Versión de API / fecha | v1 (propia) · 2026-12-13 | `v24.0` (`WHATSAPP_GRAPH_API_VERSION`) · 2026-12-14 | | | |
