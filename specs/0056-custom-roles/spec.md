# 0056 · Roles a medida con permisos

**Estado:** Approved · **Módulo dueño:** tenancy (lo usan conversations, contacts, reports y el resto) · **Fecha:** 26 de diciembre de 2026

## 1. Problema
Hoy hay tres roles fijos: administrador, supervisor y agente. Una empresa que quiere, por ejemplo, un agente que también vea informes, o alguien que solo atienda las conversaciones sin asignar y las suyas, tiene que dar de más (supervisor) o de menos (agente).

Chatwoot resuelve esto con roles a medida de seis permisos, solo en su edición paga, con niveles de conversación que se pueden marcar a la vez aunque se contradicen. Ver `docs/research/chatwoot-custom-roles.md`.

## 2. Objetivos / No objetivos
**Objetivos**
- Una persona administradora crea roles con nombre, descripción y permisos, y los asigna a personas.
- Un alcance de conversaciones por rol: todas las de sus bandejas, las sin asignar y las propias, o solo donde participa.
- Editar un rol cambia en el momento a todas las personas que lo tienen.

**No objetivos**
- Cambiar los tres roles fijos o sus permisos.
- Permisos por bandeja (una persona con un rol en una bandeja y otro en otra).
- Dar a un rol a medida lo que solo un administrador puede hacer (ver §5).

## 3. Actores, tenant y permisos
- Crear, editar y borrar roles a medida, y asignarlos: administradores (`members.manage`).
- Todas las personas ven el nombre del rol de cada miembro.
- Todo con el tenant de la sesión; un rol de otra empresa responde 404.

## 4. Flujos
### Principal
1. *Ajustes → Roles*: lista con los tres roles fijos (solo lectura, con sus permisos a la vista) y los roles a medida. **Nuevo rol** abre nombre, descripción, alcance de conversaciones y permisos por área.
2. *Ajustes → Miembros*: el selector de rol muestra los tres fijos y los roles a medida.
3. La persona con un rol a medida ve el menú y las acciones que sus permisos permiten, igual que hoy pasa con supervisor y agente.

### Alternativos y de fallo
- Borrar un rol que tienen personas: pide a qué rol pasan (por defecto agente). Sin personas, borra directo.
- Dos administradores editan el mismo rol: el segundo recibe 409 y vuelve a cargar.
- Nombre repetido en la empresa: 422 `role_name_taken`.

## 5. Reglas de negocio e invariantes
- Un rol a medida parte del agente: siempre puede leer la empresa, sus miembros, bandejas y equipos, leer y escribir contactos y conversaciones de sus bandejas, y usar y guardar sus respuestas.
- Permisos que se pueden sumar, por área:
  - **Conversaciones**: reasignar a otras personas (como supervisor), aplicar SLA.
  - **Contactos**: bloquear, borrar, fusionar.
  - **Respuestas**: gestionar respuestas y macros compartidas.
  - **Informes**: ver los informes de la empresa.
  - **Conocimiento**: gestionar la base de conocimiento.
- Quedan solo para administradores, y no aparecen en la pantalla: miembros e invitaciones, datos de la empresa, bandejas, equipos, inicio de sesión, automatizaciones, SLA (políticas), atributos, IA, integraciones y registro de auditoría. Así nadie con un rol a medida puede darse más permisos.
- Alcance de conversaciones, una sola opción:
  - **Todas las de sus bandejas** (como hoy el agente).
  - **Sin asignar y propias**: las asignadas a otra persona no aparecen ni se abren (404).
  - **Donde participa**: asignadas a la persona, o donde escribió un mensaje o una nota.
- El alcance limita la lista, los contadores, el detalle y la búsqueda. «Mis métricas» no cambia.
- Un rol tiene como máximo 50 por empresa; nombre de 1 a 40 caracteres, descripción hasta 200.
- La última persona administradora no puede pasar a un rol a medida (regla de hoy).

## 6. Concurrencia e idempotencia
- El rol lleva `version`; editar y borrar la piden.
- Borrar un rol y pasar a sus personas a otro rol ocurre en una transacción con el rol bloqueado.
- Los permisos se leen en cada petición desde la membresía con su rol: un cambio vale desde la petición siguiente.

## 7. Contratos
- `GET /roles`, `POST /roles`, `PATCH /roles/{id}`, `DELETE /roles/{id}?move_to=<rol>`.
- `Role`: `id`, `name`, `description`, `builtin`, `conversation_scope`, `permissions`, `members`, `version`.
- `Member` suma `custom_role_id` y `role_name`; `PATCH /tenant/members/{user_id}` acepta `role` (fijo) o `custom_role_id`.
- `GET /me/tenants` suma los permisos efectivos de la persona, para que el panel muestre lo que corresponde.
- Errores: 404 `not_found`, 409 `version_conflict`, 422 `role_name_taken`, 422 `invalid_permission`, 422 `role_limit`.

## 8. Datos
- Tabla `custom_roles` (`id`, `tenant_id`, `name`, `description`, `conversation_scope`, `permissions text[]`, `version`, `created_at`, `updated_at`), con RLS y nombre único por empresa sin distinguir mayúsculas.
- `tenant_memberships.custom_role_id` (FK a `custom_roles`, `ON DELETE RESTRICT`); con rol a medida, `role` queda en `agent`.
- Sin cambios en los roles fijos.

## 9. UX
- Pantalla de roles con tarjetas por área y casillas con una línea que explica cada permiso.
- En el selector de miembros los roles a medida van debajo de los fijos, con su descripción.
- Una persona con alcance limitado ve en la lista de conversaciones una nota: «Ves las sin asignar y las tuyas».

## 10. Observabilidad y auditoría
- Auditoría: `role.created`, `role.updated` (con los permisos de antes y después), `role.deleted`, `member.role_changed` (ya existe; suma el rol a medida).
- Sin métricas nuevas: un rol es configuración, y los cambios quedan en el registro de auditoría.

## 11. Tests
- Dominio: unión de permisos, permisos no permitidos, alcance.
- Integración: cada alcance en lista, detalle, búsqueda y contadores; borrar con personas; conflicto de versión.
- Aislamiento: las cuatro rutas nuevas.
- Panel: pantalla de roles, selector de miembros, menú según permisos.
- E2E: crear un rol con «Ver informes», asignarlo y que la persona vea Informes.

## 12. Criterios de aceptación
- Un agente con un rol a medida que suma «Ver informes» entra a Informes; sin él, 403.
- Con «Sin asignar y propias», una conversación asignada a otra persona no aparece ni se abre.
- Ningún rol a medida puede tener un permiso de administrador, ni por la API.

## 13. Rollout
- PR1: datos, permisos efectivos, API y pantalla de roles y miembros.
- PR2: alcance de conversaciones en lista, detalle, búsqueda y contadores.

## 14. Clarificaciones
Recomendaciones revisadas y aprobadas según la regla de trabajo de Diego («Continúa automáticamente», 24 de diciembre de 2026):
1. Los tres roles fijos se quedan; los roles a medida se suman.
2. Un rol a medida parte del agente y suma permisos; nunca los de administrador.
3. Alcance de conversaciones como una sola opción de tres.
4. Permisos más finos que Chatwoot, tomados de la lista que omni ya tiene.
5. Borrar un rol con personas pide a qué rol pasan.
6. Sin permisos por bandeja en esta spec.
7. Máximo 50 roles por empresa.
8. Dos PR: primero roles y permisos, después el alcance.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación (PR1)
- Las rutas quedaron bajo `/api/v1/tenant/roles`, junto a los miembros. `DELETE` pide `version` y `move_to` en la query.
- La lista no incluye los roles fijos (`builtin`): son tres y no cambian, así que la pantalla los muestra con sus textos. `GET /tenant/roles` devuelve además `grantable`, lo que un rol puede sumar, en el orden de la pantalla.
- `Member` suma `custom_role` (`id`, `name`, `conversation_scope`) en vez de `custom_role_id` y `role_name`. `PATCH /tenant/members/{user_id}` acepta `role` o `custom_role_id`; con los dos o ninguno responde 422 `validation_failed`.
- `GET /me/tenants` suma `custom_role` y `permissions`; `permissions` es opcional en el contrato para que un panel nuevo funcione con un servidor viejo (sin ella, el panel decide por el rol fijo).
- Se suma el permiso `conversations.reassign`, que tenían admin y supervisor sin nombre propio.
- El selector de miembros muestra el nombre del rol a medida; la descripción queda en la pantalla de roles.
- El alcance se guarda (por defecto `all`); el PR2 lo aplica y lo muestra en la pantalla.

## 17. Notas de implementación (PR2)
- El alcance se aplica en la lista (también con filtros avanzados), los contadores de las pestañas, el detalle y cada acción sobre una conversación (pasan por la misma comprobación), al empezar una conversación con un contacto y en la búsqueda de mensajes, de conversaciones y por número.
- «Donde participa» cuenta los mensajes y las notas que la persona escribió (`sender_type = 'user'`), con el índice parcial `messages_by_user_sender`. En la búsqueda de conversaciones se calcula antes la lista de esas conversaciones, para que esa búsqueda no lea la tabla de mensajes.
- Los eventos en tiempo real solo llevan identificadores; el panel vuelve a pedir los datos a la API, que ya aplica el alcance. Un aviso de mención en una conversación fuera del alcance abre «no encontrada».
- Las sugerencias de etiquetas siguen saliendo de todas las bandejas de la persona.
