# 0011 · Ciclo de vida de la conversación

**Estado:** Implemented (2026-12-13; decisiones de Claude por encargo de Diego) · **Módulo dueño:** conversations (`internal/modules/conversations`) · **Fecha:** 2026-12-13

> Backlog: [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs), Fase 2. Depende de 0010. Cubre Cv2, Cv14, Cv17, In5 · C2, C3. Referencias: ADR-0021, ADR-0022, ADR-0029, [DOMAIN_MODEL §6](../../docs/DOMAIN_MODEL.md#6-ciclo-de-vida-de-la-conversación).

## 1. Problema
Chatwoot hace find-or-create de conversaciones sin restricción en BD: dos webhooks simultáneos crean dos conversaciones del mismo contacto, y un cambio de estado desde dos pestañas se pisa. omni lo garantiza con un índice único parcial y `version`.

## 2. Objetivos / No objetivos
**Objetivos**
- Tablas `conversations`, `conversation_events` (timeline), `conversation_reads` (posición de lectura por persona) y `conversation_counters` (número visible).
- **Una conversación activa por (inbox, contacto)** (`open|pending|snoozed`): índice único parcial + bloqueo por par + `INSERT` solo si no hay activa.
- Entrante (`FindOrCreateForIncoming`, en la transacción del recibo): reutiliza la activa; si no, **reabre** la última resuelta dentro de la ventana del inbox (`reopen_window_days`, 0 = nunca); si no, crea una nueva con número nuevo.
- Un mensaje de un contacto pone `pending|snoozed` de vuelta en `open`.
- API: listar (keyset, filtros), ver, empezar conversación saliente, resolver, reabrir, marcar leído y timeline.
- **Gana el mensaje**: cada mensaje entrante sube `version`; un «resolver» decidido sobre la versión anterior da `409 version_conflict`.

**No objetivos**
- Mensajes, `last_seq`/`last_incoming_seq` reales (0012); asignación, «Tomar» (0014); `pending`/`snoozed` desde la UI, etiquetas, prioridad (0024); tiempo real (0013); pantalla (0015).

## 3. Permisos
`conversations.read` y `conversations.write` para admin, supervisor y agente. **Visibilidad**: el admin ve las conversaciones de todos los inboxes; los demás, solo las de sus inboxes (los mismos de la 0008). Una conversación de un inbox no visible es `404` (igual que si no existiera).

## 4. Flujos
- Entrante: `FindOrCreate` → `created` | `reopened` | (nada) + evento de timeline `created`/`reopened` (actor `contact`).
- Agente: `POST /conversations {inbox_id, contact_id}` → `201` nueva, `200` existente o reabierta; contacto bloqueado/borrado/borrado-legal → `409 contact_not_writable`.
- `POST …/resolve` y `…/reopen` con `If-Match`. Solo se resuelve una activa y solo se reabre una resuelta (`409 invalid_transition`); reabrir cuando ya hay otra activa del par → `409 active_conversation_exists`.
- `PUT …/read {seq}`: monótono y acotado a `last_seq`; `unread` = `last_incoming_seq` > posición leída.

## 5. Reglas e invariantes
- `(inbox_id, contact_id)` único entre activas (BD). `(tenant_id, number)` único. `status = 'resolved'` ⇔ `resolved_at` no nulo (CHECK).
- FKs compuestas a `inboxes` y `contacts` con `tenant_id`.
- Cada transición deja un evento de timeline en la misma transacción.
- El número sale de un contador por empresa en la misma transacción (un rollback lo devuelve): sin huecos.

## 6. Concurrencia
- Find-or-create: `pg_advisory_xact_lock` por par (solo evita perder la carrera en el caso común) + índice único como red de seguridad; el hecho de que dos transacciones del mismo par se turnan está probado con 10 duplicados en paralelo.
- Resolver vs. mensaje entrante: ambos bloquean la fila (`FOR UPDATE`); el que va segundo ve el resultado del primero. `TestConversations_MessageWinsOverConcurrentResolve` (12 rondas) comprueba que siempre termina `open` y con una sola activa.

## 7. Contratos
OpenAPI `paths/conversations.yaml` (7 operaciones), ETag/If-Match en estado. Permisos nuevos en `tenancy`. `inboxes.VisibleIDs`. Sin eventos de outbox todavía (llegan con 0012/0013).

## 8. Datos
Migración `20261213110000_create_conversations.sql` (4 tablas, RLS forzada). Chatwoot: `conversations.display_id` por cuenta con callback; omni: contador transaccional.

## 9–11
UX: en 0015. Observabilidad: sin logs de contenido. Tests: unitarios de dominio, e2e por el router real con simulador y worker, aislamiento de las 7 operaciones y 4 tablas (suite 0005).

## 12. Criterios de aceptación
- [x] Dos mensajes simultáneos del mismo contacto → 1 conversación (10 entregas en paralelo).
- [x] Mensaje tras resolver dentro de la ventana → la misma conversación, `open`, con evento `reopened`; fuera de la ventana → conversación nueva con número nuevo.
- [x] Resolver con versión vieja → 409; mensaje a la vez que resolver → gana el mensaje.
- [x] Contacto bloqueado → no crea conversación.
- [x] El agente solo ve conversaciones de sus inboxes; otra empresa nada.
- [x] Reabrir con otra activa → 409, nunca dos activas.

## 14. Clarificaciones (recomendaciones de Claude)
- Número visible: **secuencial por empresa** (`#1`) en vez de UUID corto.
- «Gana el mensaje»: se logra subiendo `version` con cada mensaje.
- El admin ve todo y supervisor/agente solo sus inboxes (misma regla que la 0008); si el supervisor debe ver todo, se cambia en la 0014.

## 15. Preguntas abiertas
`last_seq` y mensajes (0012). Si `pending`/`snoozed` cuentan para capacidad (0026).
