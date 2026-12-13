# 0019 · Equipos y asignación a equipo

**Estado:** Approved (Diego, 2026-12-13) · **Módulo dueño:** teams (nuevo; cambio en conversations) · **Depende de:** 0004, 0011, 0014, 0015, 0018 · **Fecha:** 2026-12-13

> Backlog: primera mitad de la línea 0023 `teams-and-availability` de la [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs) (Tm1 y la parte manual de Tm2). La numeración de carpetas sigue el orden real de trabajo: 0018 ya se usó para metadatos de la bandeja, así que WhatsApp, Telegram y OIDC tomarán los siguientes números libres cuando lleguen. Disponibilidad (en línea / ocupado / desconectado, «acepta conversaciones») va en la spec siguiente, junto a la asignación automática (0026), porque solo tiene sentido con ella.
> Referencias: [DOMAIN_MODEL](../../docs/DOMAIN_MODEL.md) (`teams`), [chatwoot-features](../../docs/research/chatwoot-features.md) Tm1–Tm2, issues #10685 y #15786, [libredesk-gap-analysis](../../docs/research/libredesk-gap-analysis.md). Solo comportamiento y diseño; no se copia código.

## 1. Problema
Hoy una conversación solo tiene bandeja y dueño. Un equipo de 3 a 10 personas necesita repartir el trabajo por tema («Facturación», «Soporte técnico») sin crear una bandeja por tema: el cliente escribe al mismo número y alguien lo deriva. En Chatwoot el equipo existe, pero cambiar de equipo deja al dueño anterior aunque no sea del equipo nuevo, y la conversación «del equipo» no se ve como una cola propia ([chatwoot-issues](../../docs/research/chatwoot-issues.md) #15786). libredesk muestra cada equipo como una vista propia en la barra lateral, que es el orden que queremos.

## 2. Objetivos / No objetivos
**Objetivos**
- Módulo `teams`: crear, renombrar y borrar equipos; añadir y quitar miembros (personas de la empresa).
- `conversations.team_id`: **derivar** una conversación a un equipo o quitarle el equipo, con rastro en la línea de tiempo.
- Al derivar a un equipo, si el dueño actual **no** es miembro del equipo nuevo, la conversación vuelve a la cola de ese equipo (sin dueño) en la misma transacción. Así nadie se queda con una conversación que ya no le toca.
- Bandeja: filtros `team_id=<id>` y `team=mine|none`, sección **Equipos** en la barra lateral (estilo libredesk) con «Mis equipos» y cada equipo propio, selector de equipo en el panel derecho y nombre del equipo en la fila.
- Ajustes → **Equipos** (administrador): lista, alta, edición y miembros.

**No objetivos** (specs propias)
- Disponibilidad, presencia consolidada y «acepta conversaciones» (siguiente spec).
- Asignación automática dentro del equipo y drenado de la cola al conectarse (0026).
- Que pertenecer a un equipo dé acceso a una bandeja: **la visibilidad sigue siendo la del inbox** (0008). Un equipo organiza, no da permisos.
- Conteos por pestaña o por equipo, SLA por equipo, informes por equipo (0032).

## 3. Permisos
| Permiso | admin | supervisor | agent |
|---|---|---|---|
| `teams.read` (lista y miembros) | sí | sí | sí |
| `teams.manage` (alta, cambios, borrar, miembros) | sí | no | no |

Derivar a un equipo usa `conversations.write` y una regla de dominio, igual que el traspaso de la 0014: **el dueño** de la conversación, **cualquier miembro del inbox si no tiene dueño** (triar la cola) y **supervisor o administrador** siempre. El resto recibe `403 forbidden`.

## 4. Datos (migraciones nuevas)
- `teams(tenant_id, id, name, description, created_at, updated_at)`: id UUIDv7, `name` 1–60 caracteres recortados, `description` ≤ 200. Único `(tenant_id, lower(name))`. Máximo 100 equipos por empresa (se comprueba con la fila de la empresa bloqueada). RLS con el patrón de la 0002.
- `team_members(tenant_id, team_id, user_id, created_at)`: PK `(team_id, user_id)`, FK `(tenant_id, team_id)` a `teams` `ON DELETE CASCADE` y FK `(tenant_id, user_id)` a `memberships` `ON DELETE CASCADE` (quien deja la empresa sale de sus equipos en la misma sentencia, como en `inbox_members`). Índice `(tenant_id, user_id)`. RLS.
- `conversations.team_id` nulo, FK `(tenant_id, team_id)` a `teams` con `ON DELETE SET NULL (team_id)`; índice parcial `(tenant_id, team_id, last_activity_at DESC) WHERE team_id IS NOT NULL` para la cola del equipo.

| Chatwoot | omni |
|---|---|
| `teams` con `account_id`, `team_members` sin `account_id` (CW-F9) | `team_members` lleva `tenant_id` y FK compuestas: un miembro de otra empresa no se puede insertar ni por error |
| Nombre único sin normalizar | Único sin distinguir mayúsculas; carrera de dos altas → una gana, la otra `409` |
| Cambiar de equipo conserva un dueño ajeno al equipo | Se libera en la misma transacción y queda en la línea de tiempo |

## 5. API
| Operación | Detalle |
|---|---|
| `GET /api/v1/teams` | Todos los equipos de la empresa con `member_count` y `is_member` (de quien pregunta), ordenados por nombre. `teams.read`. |
| `POST /api/v1/teams` | `{name, description?}` → `201`. `409 team_name_taken`, `422 validation_failed`, `422 team_limit_reached`. `teams.manage`. |
| `GET /api/v1/teams/{id}` | El equipo. `404` si no existe en la empresa. |
| `PATCH /api/v1/teams/{id}` | `{name?, description?}`; un campo ausente conserva su valor. Mismos errores que el alta. |
| `DELETE /api/v1/teams/{id}` | `204`. Las conversaciones del equipo quedan sin equipo (FK), conservan dueño e historial. |
| `GET /api/v1/teams/{id}/members` | Personas con nombre, email y rol. `teams.read`. |
| `POST /api/v1/teams/{id}/members` | `{user_ids:[…]}` (máx. 50 por llamada). Idempotente (`ON CONFLICT DO NOTHING`). Un id que no es miembro de la empresa → `422 invalid_member` y no se añade nadie. `teams.manage`. |
| `DELETE /api/v1/teams/{id}/members/{user_id}` | `204`, también si ya no estaba. Sus conversaciones asignadas **no** cambian de dueño (decisión §9). |
| `PUT /api/v1/conversations/{id}/team` | `{team_id\|null}`, `If-Match` obligatorio (`428`, `409 version_conflict`). Sube `version`. Mismo equipo → sin cambios ni evento. Equipo inexistente o de otra empresa → `422 unknown_team`. |
| `GET /api/v1/conversations` | + `team_id=<uuid>` o `team=mine\|none` (`team` se ignora si viene `team_id`). `mine` = equipos de quien pregunta. Combina con `assignee` (`team_id=<id>&assignee=unassigned` = cola del equipo). |
| `Conversation` (schema) | + `team_id`. El nombre lo resuelve la interfaz con `GET /api/v1/teams` (una consulta, sin `JOIN` entre módulos ni N+1). |

Línea de tiempo: `team_changed` con el actor y `target_id` = equipo nuevo (`null` = sin equipo); si se libera al dueño, además `unassigned`. Tiempo real: `conversation.updated` (solo ids), como en 0014 y 0018. El borrado de un equipo no escribe en las líneas de tiempo (es una acción de configuración, no de la conversación).

## 6. Concurrencia e idempotencia
- Alta y renombrado: el índice único decide. Test: 10 altas simultáneas con el mismo nombre en distinta capitalización → 1 `201` y 9 `409`.
- Límite de 100: se cuenta con la fila de la empresa `FOR UPDATE`. Test: con 99 equipos, 5 altas a la vez → 1 éxito y 4 `422 team_limit_reached`.
- Derivar: `FOR UPDATE` de la conversación + `version` (ADR-0022). La comprobación «¿el dueño es del equipo?» se hace dentro de la misma transacción con `team_members`. Test: 20 derivaciones paralelas con el mismo `If-Match` → 1 `200`, 19 `409`, un solo `team_changed`.
- Quitar a alguien de un equipo mientras se deriva una conversación suya: el bloqueo de la conversación no cubre `team_members`, así que se acepta cualquiera de los dos órdenes; el resultado siempre es coherente con el estado al confirmar (o sigue con dueño porque aún era miembro, o se libera). Lo documenta un test.
- Añadir miembros es idempotente; repetir la llamada no crea filas ni errores.

## 7. Seguridad
- Tenant de la sesión, nunca del payload; todas las consultas filtran por `tenant_id` y RLS.
- `422 unknown_team` y `422 invalid_member` no distinguen «no existe» de «es de otra empresa».
- Suite 0005: `listTeams`, `createTeam`, `getTeam`, `updateTeam`, `deleteTeam`, `listTeamMembers`, `addTeamMembers`, `removeTeamMember`, `setConversationTeam` y el filtro `team`; tablas `teams` y `team_members` sembradas.
- Los nombres de equipo no son secretos pero no se registran en logs junto al contenido de mensajes.

## 8. Frontend (estilo libredesk, funciones de Chatwoot)
- **Barra lateral de la bandeja**: bajo las vistas actuales, sección **Equipos** con «Mis equipos» y una entrada por cada equipo propio (icono de grupo + nombre). Cada entrada es la misma bandeja con `?team=…` en la URL, así que funciona con filtros, atajos `j/k` y la paleta `Ctrl/Cmd+K` («Ir a equipo…»).
- **Fila**: el nombre del equipo como etiqueta discreta junto al número.
- **Panel derecho → Acciones**: Select de **Equipo** (shadcn) encima de Prioridad, con «Sin equipo». Si derivar va a liberar al dueño, el Select avisa antes: «Ana no está en Facturación: la conversación volverá a la cola del equipo».
- **Selector de dueño**: los miembros del equipo de la conversación aparecen primero, en su grupo.
- **Ajustes → Equipos** (solo admin; supervisor y agente no ven la entrada): tabla con nombre, descripción y nº de miembros; diálogo de alta y edición; página del equipo con miembros (añadir con un combobox de personas de la empresa, quitar con confirmación); borrar con un diálogo que avisa de que sus conversaciones quedarán sin equipo y conservarán dueño e historial (sin contarlas: no hay conteos por equipo, ver §2).
- Estados: cargando (esqueleto), vacío («Aún no hay equipos»), error con reintentar. Todo en i18n es/en.

## 9. Clarificaciones (decisiones de Claude, aprobadas por Diego el 2026-12-13)
- P: ¿Un equipo da acceso a las bandejas? → R: **No.** La visibilidad es solo del inbox; el equipo organiza el trabajo dentro de lo que ya ves. Evita dos fuentes de permisos.
- P: ¿Quién crea y edita equipos? → R: **Solo administradores**, como las bandejas. Supervisores y agentes los ven para derivar.
- P: ¿Qué pasa con el dueño al derivar? → R: **Se libera si no es del equipo nuevo**; si lo es, se queda. Quitar el equipo (`null`) no toca al dueño.
- P: ¿Quitar a alguien del equipo le quita sus conversaciones? → R: **No.** Sería un cambio masivo e invisible; quien gestiona el equipo lo reasigna a mano. La asignación automática (0026) podrá tenerlo en cuenta.
- P: ¿Un agente puede derivar? → R: **Sí**, si es el dueño o la conversación está en la cola sin dueño. Es el caso normal: «esto es de Facturación».

## 10. Criterios de aceptación
- [ ] Un admin crea «Facturación», añade a Ana y a Luis; un agente ve el equipo pero no puede editarlo (`403`).
- [ ] Dos altas simultáneas del mismo nombre: una `201`, otra `409 team_name_taken`.
- [ ] Derivar una conversación de Pedro (no miembro) a «Facturación» la deja sin dueño en la cola del equipo, con `team_changed` y `unassigned` en la línea de tiempo.
- [ ] Derivar una de Ana (miembro) conserva a Ana.
- [ ] `team=mine` devuelve solo conversaciones de mis equipos y de inboxes que veo.
- [ ] Borrar el equipo deja sus conversaciones sin equipo y con su dueño.
- [ ] Ningún endpoint nuevo devuelve ni acepta datos de otra empresa (suite 0005).
- [ ] La lista sigue haciendo un número constante de consultas por página.

## 11. Tests
Unitarios de dominio (nombre, reglas de quién deriva, liberación del dueño); integración con Testcontainers para el módulo y para `SetTeam`; concurrencia de §6; aislamiento §7; vitest de los componentes nuevos (Select de equipo con aviso, página de miembros); Playwright: admin crea equipo y añade un agente, el agente deriva una conversación de la cola y la ve en «Mis equipos».

## 12. Cómo probarlo en local
1. `make infra-up` y `make dev`. Entra como administrador y crea una bandeja **Simulator** (spec 0017, §10). Invita a un agente (o usa el que ya tengas) y añádelo a la bandeja.
2. **Ajustes → Equipos → Crear equipo**: «Facturación». Entra en él y añade al agente.
3. Genera una conversación: `scripts/send-test-webhook.sh '<URL del webhook>' <secreto> ana "Hola, tengo un problema con mi factura"`.
4. Tómala como administrador. Panel derecho → **Equipo: Facturación**: verás el aviso de que volverá a la cola (tú no eres del equipo). Confirma: en la línea de tiempo aparecen «derivada a Facturación» y «sin dueño».
5. Entra como el agente: en la barra lateral, **Equipos → Facturación** muestra la conversación. Tómala y vuelve a derivarla a «Sin equipo»: sigue siendo tuya.
6. Conflicto: abre la misma conversación en dos pestañas y cambia el equipo en las dos: la segunda avisa de que cambió y recarga.
7. Tests: `make check`; con Docker `make test-int` (o `go test -tags=integration ./internal/modules/teams/... ./internal/bootstrap -run Team`); `pnpm -C web --filter @omni/dashboard test -- teams`; `pnpm -C web e2e` (con `make dev` en marcha).
