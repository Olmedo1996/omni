---
name: new-channel
description: Guía la integración de un canal de mensajería (Telegram, WhatsApp Cloud API, email…) como adaptador de proveedor: investigación con docs oficiales, matriz de capacidades, spec, verificación de webhook, ingestión idempotente, envío y tests con fixtures. Usar al empezar un canal nuevo.
argument-hint: <canal, p.ej. telegram>
disable-model-invocation: true
---
Canal: $ARGUMENTS

Antes de nada lee `docs/MESSAGING_AND_CHANNELS.md`, ADR-0007, ADR-0008, ADR-0025, ADR-0028 y la guía `docs/guides/channels/` del canal si existe.

1. **Investigar** (subagente `researcher`): documentación OFICIAL vigente del proveedor → `docs/research/providers/$ARGUMENTS.md` (versión de API, fecha de consulta, URLs). Opcional: `/chatwoot-ref` para ver cómo lo resuelve Chatwoot y qué falla.
2. **Matriz de capacidades**: rellena la columna en `docs/channels/CAPABILITIES.md` (versión de API y fecha).
3. **Spec** con `/spec` y `/clarify`. Debe cubrir como mínimo:
   - Verificación del webhook (firma HMAC / secret token / handshake) en tiempo constante; rechazo sin procesar si falla.
   - Recepción: guardar el recibo crudo en `webhook_receipts` con unique `(channel_connection_id, provider_event_id)` y `ON CONFLICT DO NOTHING`, encolar con River `InsertTx` y responder 200 rápido. Nada de llamadas de red dentro de la transacción.
   - Procesamiento idempotente: unique `(tenant_id, channel_connection_id, provider_message_id)`; estados de entrega monótonos.
   - Envío: job con clave de idempotencia; llamada al proveedor fuera de transacción; reintentos con backoff según los errores documentados; rate limits.
   - Credenciales por tenant cifradas (`channel_connections`); variables de `.env` solo para desarrollo; el canal se activa con su `*_ENABLED`.
   - Logs sin contenido de mensajes, tokens ni payloads.
4. **Plan y tareas** con `/plan-feature`; revisa con `/analyze`.
5. **Implementación**: adaptador en el módulo `channels` detrás del puerto de proveedor; fixtures saneados en `testdata/` (nunca datos reales); tests de contrato del adaptador; test de concurrencia con `/concurrency-test` ("webhook repetido ×10 = 1 mensaje").
6. **Prueba manual**: `make tunnel` + scripts de `scripts/channels/` + guía del canal. Documenta un runbook breve (errores típicos y cómo diagnosticarlos) en la guía del canal.
