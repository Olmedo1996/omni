# Matriz de capacidades por canal

> Se rellena al investigar cada proveedor con su documentación oficial. Indicar versión de API y fecha de verificación.

| Capacidad | simulator | whatsapp | telegram | webchat | email |
|---|---|---|---|---|---|
| Entrada texto | ✅ | ✅ | | | |
| Entrada media | ✅ | Meta ✅ · 0020: tarjeta con texto, sin descarga | | | |
| Salida texto | ✅ | ✅ 1–4096 caracteres, solo con la ventana abierta | | | |
| Salida media | ✅ | Meta ✅ · 0020: no (spec de adjuntos) | | | |
| Plantillas | n/a | ✅ aprobadas en WhatsApp Manager · 0020: solo variables de cuerpo | | | |
| Ventana de atención | n/a | 24 h desde el último mensaje del cliente al número | | | |
| Confirmación de entrega | ✅ | ✅ `sent`, `delivered`, `failed` por webhook | | | |
| Confirmación de lectura | ✅ | ✅ `read` del cliente · marcar leído hacia el cliente: no en 0020 | | | |
| Reacciones | ✅ | Meta ✅ · 0020: se descartan con métrica | | | |
| Edición / borrado | ✅ | Sin verificar en la doc. de Meta; 0020: no | | | |
| Hilos | n/a | Respuesta citada (`context`) · 0020: no | | | |
| Verificación de webhook | HMAC | `GET` con `hub.verify_token` + HMAC-SHA256 `X-Hub-Signature-256` con el App Secret | | | |
| Idempotencia de envío | ✅ | No hay clave de Meta: tiempo agotado tras enviar → `unknown` | | | |
| Rate limits | configurable | Por número (`130429`, `131056`) y límite de mensajería del número | | | |
| Versión de API / fecha | v1 (propia) · 2026-12-13 | `WHATSAPP_GRAPH_API_VERSION` (se fija al implementar) · 2026-12-14 | | | |
