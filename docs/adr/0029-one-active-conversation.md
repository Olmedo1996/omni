# ADR-0029 · Una conversación activa por contacto e inbox

**Estado:** Proposed (recomendación; pendiente de confirmar) · **Fecha:** 2026-11-23

## Contexto
Si un contacto escribe dos veces seguidas (o el proveedor reintenta), pueden crearse dos conversaciones para lo mismo y dos agentes atenderlo en paralelo. Chatwoot ofrece la opción por inbox de "bloquear a una sola conversación".

## Decisión propuesta
- Por defecto, en cada inbox un contacto tiene **como máximo una conversación activa** (`open`, `pending` o `snoozed`). Los mensajes nuevos se agregan a ella.
- Garantizado por la base de datos con un índice único parcial (`UNIQUE (inbox_id, contact_id) WHERE status IN ('open','pending','snoozed')`) y un find-or-create con `INSERT ... ON CONFLICT DO NOTHING`.
- Si la última conversación está `resolved`: se **reabre** si se resolvió hace menos de N días (configurable por inbox, por defecto 7); si no, se crea una nueva.
- Inboxes de **email** pueden desactivarlo: cada hilo de correo nuevo es una conversación.

## Consecuencias
Elimina por diseño las conversaciones duplicadas. Ver `docs/plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md §2`.
