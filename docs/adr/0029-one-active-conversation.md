# ADR-0029 · Una conversación activa por contacto e inbox

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Si un contacto escribe dos veces seguidas (o el proveedor reintenta), pueden crearse dos conversaciones para lo mismo y dos agentes atenderlo en paralelo. Chatwoot ofrece la opción por inbox de "bloquear a una sola conversación".

## Decisión
- Por defecto, en cada inbox un contacto tiene **como máximo una conversación activa** (`open`, `pending` o `snoozed`). Los mensajes nuevos se agregan a ella.
- Garantizado por la base de datos con un índice único parcial (`UNIQUE (inbox_id, contact_id) WHERE status IN ('open','pending','snoozed')`) y un find-or-create con `INSERT ... ON CONFLICT DO NOTHING`.
- Si la última conversación está `resolved`: se **reabre** si se resolvió hace menos de N días (configurable por inbox, por defecto 7); si no, se crea una nueva.
- Inboxes de **email** pueden desactivarlo: cada hilo de correo nuevo es una conversación.

## Comparación con Chatwoot (v4.11.2-1416, rama develop)
- Por defecto Chatwoot añade el mensaje a la última conversación no resuelta del contacto en ese inbox y, si no hay, crea otra (`app/services/whatsapp/incoming_message_base_service.rb:121-124`, igual en Telegram). Con la opción de inbox "bloquear a una sola conversación" reutiliza siempre la última, aunque esté resuelta.
- Lo hace en la aplicación, sin restricción en la base de datos: dos webhooks simultáneos pueden crear dos conversaciones. omni conserva el mismo comportamiento visible y lo garantiza con el índice único parcial.

## Consecuencias
Elimina por diseño las conversaciones duplicadas. Ver `docs/plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md §2`.
