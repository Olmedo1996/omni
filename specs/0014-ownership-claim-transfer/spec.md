# 0014 · Dueño de la conversación: tomar, asignar y traspasar

**Estado:** Implemented (2026-12-13; decisiones de Claude por encargo de Diego) · **Módulo dueño:** conversations · **Fecha:** 2026-12-13

> Backlog: [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs), Fase 2. Depende de 0012 y 0013. Referencias: ADR-0030, ADR-0022, ADR-0041.

## 1. Problema
En Chatwoot «tomar» una conversación no es atómico (dos agentes pueden creer que la tienen) y cualquiera responde sin saber si el contacto escribió mientras tanto. omni lo garantiza en la base de datos y avisa antes de enviar.

## 2. Objetivos / No objetivos
**Objetivos**
- `conversations.assignee_id` (+ `assigned_at`), con la membresía como FK `ON DELETE SET NULL`: si el dueño deja la empresa, la conversación vuelve a la cola, no se bloquea.
- **Tomar** (`POST …/claim`): atómico bajo el bloqueo de la fila; de dos personas que pulsan a la vez gana una y la otra recibe `409 already_claimed`.
- **Asignar / traspasar / liberar** (`PUT …/assignee {user_id|null}` con `If-Match`): el dueño puede entregar la suya; supervisor y administrador siempre; el resto `403 forbidden`.
- Solo los **miembros del inbox** son asignables (`422 not_assignable`); un administrador que no fue añadido al inbox no puede tomarla (regla de 0008).
- Rastro en la línea de tiempo: `claimed`, `assigned`, `transferred`, `unassigned` con actor y destino.
- Filtro de la lista `assignee=me|unassigned` («mis conversaciones» y «cola»).
- **`reply_policy = assignee_only`** (ADR-0030): solo el asignado responde al contacto (`403 not_assignee`); las notas internas no cuentan como respuesta.
- **Nadie responde a ciegas**: `last_seen_seq` en el envío; si el contacto escribió después, `409 new_messages`.
- Cada cambio de dueño se anuncia por tiempo real (`conversation.updated`).

**No objetivos**
- Participantes y «solicitar traspaso» (el dueño acepta): quedan para una spec posterior; asignación automática y equipos (0023); presencia / «escribiendo» (Valkey); pantalla (0015).

## 3. Permisos
`conversations.write` para todo; la regla de quién puede reasignar es de dominio (dueño o supervisor/administrador). Visibilidad como en 0011.

## 4. Concurrencia
`Claim` y `Assign` toman `FOR UPDATE` de la conversación; el que llega segundo ve el resultado del primero. `version` sube con cada cambio de dueño: un «resolver» o «asignar» decidido sobre la versión anterior da `409 version_conflict`. Test: 20 «Tomar» en paralelo de dos personas → exactamente 1 `200` y 19 `409`, un solo evento `claimed`.

## 5. Contratos y datos
OpenAPI: `claimConversation`, `assignConversation`; `assignee_id` en `Conversation`; `target_id` y nuevos `kind` en los eventos; `assignee` en la lista; `last_seen_seq` en el envío. Migración `20261213130000_conversation_ownership.sql` (usa `ON DELETE SET NULL (assignee_id)`, PostgreSQL ≥ 15).

## 6. Seguridad
Un id de otra empresa en `user_id` se responde igual que el de alguien que no es miembro (`422 not_assignable`): no revela quién existe. Aislamiento de las dos operaciones nuevas y del filtro en la suite 0005.

## 7. Criterios de aceptación
- [x] Tomar es atómico (1 ganador de 20 intentos).
- [x] Solo miembros del inbox pueden ser dueños; fuera del inbox/empresa se responde `404`.
- [x] Un compañero que no es dueño ni responsable no puede traspasar (`403`); el dueño sí; un supervisor puede liberar.
- [x] `assignee_only` bloquea al que no es dueño, también con la conversación sin dueño; las notas pasan.
- [x] `last_seen_seq` desfasado → `409 new_messages`.
- [x] Línea de tiempo con `claimed`, `transferred` y `unassigned`.
