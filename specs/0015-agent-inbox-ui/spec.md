# 0015 · Bandeja del agente (UI)

**Estado:** Implemented · **Módulo dueño:** conversations (frontend) · **Fecha:** 2026-12-13

## 1. Problema
El backend de conversaciones, mensajes, tiempo real y propiedad (0011–0014) no tiene pantalla: el agente no puede ver ni contestar nada.

## 2. Objetivos / No objetivos
- Objetivos: lista de conversaciones con filtros (mías, sin asignar, abiertas, resueltas), hilo de mensajes, composer (respuesta y nota interna), tomar / soltar / resolver / reabrir, asignar a un miembro, estado de entrega, actualización en vivo con resincronización.
- No objetivos: adjuntos, plantillas, macros, etiquetas, búsqueda, presencia/escritura, panel de contacto completo (solo cabecera con nombre), vistas guardadas.

## 3. Actores y permisos
Agente, supervisor, admin (rol del backend; el frontend solo oculta lo que el backend rechazaría). El tenant nunca viaja desde la UI: sale de la sesión.

## 4. Flujos
- Principal: abrir `/` → lista (cursor) → elegir conversación (`/c/$id`) → leer hilo → "Tomar y responder" si está en cola → escribir → enviar (clave `client_message_id` generada por el composer; reintentar reutiliza la misma).
- Fallo: 409 `already_claimed` (otro la tomó → refresca y avisa), 409 `new_messages` (el contacto escribió mientras redactabas → se muestra el mensaje nuevo y el texto se conserva), 403 `not_assignee`, 409 `version_conflict` (refresca), 429 (aviso con espera).

## 5. Reglas
- El hilo se ordena por `seq`; los mensajes se deduplican por id al fusionar tiempo real y refetch.
- `last_seen_seq` = último mensaje del contacto visible.
- Notas internas se distinguen visualmente y nunca llevan estado de entrega.

## 6. Concurrencia e idempotencia
La garantiza el backend (0012, 0014). La UI: `client_message_id` estable por borrador; un envío en curso deshabilita el botón; `If-Match` con la `version` leída.

## 7. Contratos
Sin cambios de API. Consume `/api/v1/conversations*` y el WebSocket `/api/v1/realtime` (0013): eventos solo con ids → la UI invalida las consultas afectadas; `resync` invalida todo; reconexión con espera exponencial acotada.

## 9. UX
- Tres columnas (`AppColumns`): filtros+lista | hilo | (panel de contacto, fuera de alcance). En pantallas pequeñas la lista y el hilo son vistas separadas.
- Componentes shadcn: `Tabs`-like filtros con `Button` segmentado, `DropdownMenu` para asignar/acciones, `Select`, `Textarea`, `Badge`, `Avatar`, `Skeleton`, `Empty`, `Tooltip`. Diálogo de confirmación solo para acciones destructivas (ninguna en 0015; resolver no lo es: es reversible y se ofrece "Deshacer" reabriendo).
- Estados: cargando (skeleton solo la primera vez), vacío, error con reintentar, sin conexión (aviso discreto "Reconectando…").
- Atajos: `Ctrl/Cmd+Enter` envía.
- i18n es/en; accesible (roles, foco, `aria-live` para mensajes nuevos).

### Addendum · productividad
Hecho: panel de contacto junto a la conversación (≥ `lg`), atajos `j`/`k`/`?`, paleta `Ctrl/Cmd+K` con filtros, navegación y acciones de la conversación abierta; los atajos de una tecla nunca actúan mientras se escribe.
Conteos en las pestañas: `GET /api/v1/conversations/counts` (mías, sin asignar, abiertas, resueltas; solo inboxes visibles).
Virtualización de lista e hilo con `@tanstack/react-virtual` (ADR-0042); el hilo baja solo al mensaje nuevo salvo que la persona haya subido. La lista pagina por cursor de 30 en 30.

## 10. Tests
Adaptador contra MSW (mapeo y errores), página con MSW (lista, abrir, enviar, tomar, conflicto 409), reducer de eventos realtime.
