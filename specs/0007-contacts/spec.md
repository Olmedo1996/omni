# 0007 · Contactos, identidades por conexión, notas y bloqueo

**Estado:** Implemented (2026-12-12) · **Módulo dueño:** contacts (backend `internal/modules/contacts`, frontend `web/apps/dashboard/src/modules/contacts`) · **Fecha:** 2026-12-11

> Primera spec de la Fase 2 en el [backlog de la 0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs). Depende de la [0004](../0004-tenancy-memberships/spec.md) (empresa activa, roles) y de la [0006](../0006-web-shell-i18n/spec.md) (shell, `packages/ui`, i18n). Cubre C1–C4, C7 y C8 (la parte propia del contacto, §2) de [chatwoot-features.md](../../docs/research/chatwoot-features.md) y la normalización de email y teléfono. Investigación: [chatwoot-contacts.md](../../docs/research/chatwoot-contacts.md).
> **Reparto con la 0008** (`inboxes-and-connections`, se escribe en paralelo y se implementa **antes**): la 0008 es dueña de `ChannelConnection`; esta spec es dueña de `Contact` y `ContactIdentity`, que **referencia** la conexión. Lo que esta spec necesita de la 0008 está en §8.4. No define conexiones.

## 1. Problema

Todo lo que viene después (ingesta, conversaciones, mensajes, bandeja) cuelga de "quién escribe". Sin contactos no hay a quién asignar una conversación ni dónde guardar sus datos. En Chatwoot ([investigación](../../docs/research/chatwoot-contacts.md) §7):

- El email es único pero **sensible a mayúsculas** y el teléfono **no es único**: dos peticiones a la vez crean duplicados.
- La identidad por canal (`contact_inboxes`) **no lleva `account_id`**, cuelga del inbox y, al chocar, **se pasa en silencio a otro contacto**: una conversación puede aparecer en otra persona sin rastro.
- El bloqueo se aplica distinto en cada canal, descarta los mensajes sin dejar rastro y no guarda quién bloqueó ni por qué.
- Borrar es un borrado real en cascada asíncrona y puede quedar a medias; no existe un flujo para una petición legal de supresión de datos.
- Cualquier agente edita datos de contacto (incluido el email, que mueve identidades).

## 2. Objetivos / No objetivos

### Objetivos
- **Contacto**: nombre opcional, email y teléfono normalizados, únicos por empresa.
- **Identidad de contacto**: identificador externo del contacto en una **conexión** concreta; única por `(empresa, conexión, id externo)`; creada solo por la ingesta, con find-or-create atómico e idempotente.
- **Notas** internas del contacto, **bloqueo** con autor, fecha y motivo, y **historial de cambios** del contacto.
- **Borrado lógico** con restauración (manual por un admin y automática si el contacto vuelve a escribir) y una acción aparte, **Eliminar datos personales**, irreversible, para peticiones legales.
- API de listado (cursor), búsqueda simple, detalle y edición con `version`.
- Una página **Contactos** en el dashboard (lista, ficha, notas, historial, bloquear, borrar, restaurar, eliminar datos personales), en es/en.
- Una API Go pública del módulo (paquete raíz) para que ingesta y conversaciones resuelvan contactos y consulten el bloqueo sin importar su interior.

### No objetivos (van en la spec indicada)
- Fusión de contactos, "iniciar conversación desde el contacto" y crear identidades a mano → 0025.
- Etiquetas y atributos personalizados de contacto → 0024. Aquí no hay columnas para ellos.
- Avatar, tipo visitante/lead/cliente, empresas, geolocalización, importar/exportar, filtros avanzados → Fase 5 (C11–C19).
- **Lista de conversaciones del contacto** (C8 en su parte de conversaciones) → 0011 (consulta) y 0015 (panel de la bandeja). No existe `conversations` todavía.
- Resolver las conversaciones activas de un contacto bloqueado → 0011.
- Vaciar mensajes y adjuntos de un contacto anonimizado → 0012 (obligación en §8.5).
- Descartar mensajes de bloqueados y su métrica → 0010 (obligación en §8.5).
- Búsqueda dentro de mensajes → 0031.
- Eventos de dominio (§7): ningún módulo los consume aún.
- Panel de contacto dentro de la bandeja → 0015.

## 3. Actores, tenant y permisos

Los contactos pertenecen a la empresa y los ven **todos sus miembros**, sea cual sea el inbox. Permisos nuevos, añadidos a la lista de la 0004:

| Permiso (código) | admin | supervisor | agent |
|---|---|---|---|
| `contacts.read` · ver lista, ficha, notas e historial | ✓ | ✓ | ✓ |
| `contacts.write` · crear, editar, crear/editar notas propias | ✓ | ✓ | ✓ |
| `contacts.block` · bloquear y desbloquear | ✓ | ✓ | — |
| `contacts.delete` · borrar, restaurar, ver "Eliminados", borrar notas ajenas | ✓ | — | — |
| `contacts.erase` · eliminar datos personales | ✓ | — | — |

- Sin permiso → 403 `forbidden`. Un contacto de otra empresa o inexistente → 404 `not_found` (nunca distinguir).
- Un contacto **borrado** solo lo ve quien tiene `contacts.delete`; para el resto responde 404.
- Una nota la edita su **autor**; la borra su autor o quien tenga `contacts.delete`.
- **Ingesta** (spec 0010, proceso `ingest`/`worker`): resuelve contactos por identidad con el tenant de la conexión validada, nunca del payload. Es el único creador de identidades en esta spec.

## 4. Flujos

### Principal · un mensaje entrante resuelve su contacto (lo llama la 0010)
1. La ingesta tiene el `tenant_id` y la `connection_id` de la conexión validada y el `external_id` normalizado por su adaptador.
2. Llama a `contacts.ResolveByIdentity` dentro de su transacción (§7, API Go). El módulo: busca la identidad; si no existe busca un contacto por la pista (`phone` en WhatsApp, `email` en email); si no, crea el contacto; crea la identidad con `ON CONFLICT`.
3. Devuelve el contacto, si se creó, si se restauró y si está bloqueado. La ingesta descarta los bloqueados.

### Principal · un agente gestiona contactos
- Busca en la página Contactos, abre la ficha, edita nombre/email/teléfono, añade una nota.
- Un supervisor o admin bloquea (con motivo opcional) o desbloquea.
- Un admin borra (el contacto sale de las listas) y desde "Eliminados" lo restaura.
- Un admin ante una petición legal usa **Eliminar datos personales**: confirma escribiendo el nombre; el contacto queda anonimizado.

### Alternativos y de fallo
- **Duplicado al editar o crear**: el email o teléfono ya es de otro contacto → 409 `duplicate_contact` con `existing_contact_id` (en la 0025 se ofrecerá fusionar). Si el existente está **borrado** → 409 `duplicate_deleted_contact` sin id: "pide a un admin que lo restaure".
- **Edición simultánea**: la segunda recibe 409 `version_conflict` y la UI muestra los datos actuales.
- **Contacto borrado que vuelve a escribir** (`ResolveByIdentity` lo encuentra con `deleted_at`): si **no está bloqueado**, se restaura solo (`deleted_at = NULL`) y el historial anota `restored_by_message`. Si está bloqueado, sigue borrado y devuelve `blocked`.
- **Contacto anonimizado**: sus identidades se borraron; un mensaje nuevo del mismo número crea un contacto **nuevo** sin relación con el anterior.
- **Bloqueado**: la ingesta lo descarta; un agente no puede iniciar conversación con él (`contact_blocked`, lo aplican 0011/0025 con `contacts.IsBlocked`).
- **Restaurar un anonimizado** → 409 `contact_erased`.
- **Teléfono con formato inválido** → 422 (no se "vuelve al anterior en silencio" como en Chatwoot).

## 5. Reglas de negocio e invariantes

1. Todo contacto, identidad, nota y evento lleva `tenant_id` con RLS. El tenant sale de la sesión o de la conexión validada, nunca del payload.
2. **Email normalizado**: se recorta y se pasa a minúsculas, formato validado con `net/mail`, máximo 254 caracteres y **solo ASCII** (un email con caracteres no ASCII se rechaza con 422: así Go y PostgreSQL normalizan igual). Único por empresa si existe.
3. **Teléfono normalizado**: se eliminan espacios, guiones, puntos y paréntesis; debe quedar en **E.164** (`^\+[1-9][0-9]{1,14}$`). No se adivina país: sin `+` es un 422. Sin librería de teléfonos (sin ADR). Único por empresa si existe.
4. `name` opcional, 1–200 caracteres tras recortar (vacío → `NULL`). No se inventan nombres. Si el proveedor trae un nombre de perfil, `ResolveByIdentity` lo usa **solo si el contacto no tiene nombre**, lo recorta, lo trunca a 200 caracteres y lo descarta si queda vacío o con caracteres de control (un nombre de perfil raro nunca debe romper la ingesta). El `external_id` debe tener 1–255 caracteres; si no, `ErrInvalidExternalID` y la ingesta lo trata como mensaje no procesable.
5. **Identidad**: única por `(tenant_id, connection_id, external_id)`; el contacto y la conexión son de la **misma empresa** (FK compuestas). Nunca se mueve de contacto: no existe esa operación en esta spec (la fusión es de la 0025). Si dos contactos reclaman la misma identidad, gana la primera por la constraint y el otro no se crea.
6. **Pistas de coincidencia** (`MatchPhone`, `MatchEmail`): si una pista no cumple el formato de §5.2–5.3 se **ignora** (no es un error: el proveedor manda lo que manda y la identidad por `external_id` basta). Solo las manda el adaptador de WhatsApp (teléfono) y el de email (email), que son valores que verifica el proveedor o el buzón. Nunca se une por nombre y nunca en Telegram ni widget. La coincidencia incluye contactos borrados (se restauran según §4).
7. **Borrado lógico**: `deleted_at`, `deleted_by`. Los datos se conservan. Un contacto borrado **sigue ocupando** su email y teléfono (por eso el 409 de §4). Las identidades se conservan.
8. **Bloqueo**: `blocked_at`, `blocked_by`, `block_reason` (≤ 500 caracteres, opcional). Bloquear dos veces no cambia nada (idempotente). Desbloquear limpia los tres campos y deja el historial.
9. **Eliminar datos personales** (`erased_at`): en una transacción pone `name`, `email`, `phone` a `NULL`, borra las notas y las identidades del contacto, marca `deleted_at` y `erased_at` y anota el evento `erased` (sin datos personales: quién y cuándo). Irreversible. El `id` del contacto se conserva para que conversaciones y reportes no queden huérfanos. No se guarda ningún hash del teléfono o email. Un anonimizado puede estar bloqueado: el bloqueo se **limpia** (ya no hay a quién bloquear).
10. **Notas**: texto plano 1–5.000 caracteres. Se borran de verdad (la regla de conservar datos es del contacto, no de sus notas). Editar marca `edited_at`.
11. **Historial** (`contact_events`): solo guarda **nombres de campos** cambiados, nunca valores (evitar copiar datos personales). Es solo de lectura y sobrevive a la anonimización.
12. `version` entero que sube en cada cambio del contacto (datos, bloqueo, borrado, restauración); la API devuelve `ETag` y exige `If-Match` en `PATCH` (ADR-0022).
13. Un contacto sin email, teléfono ni identidades es válido (creado a mano solo con nombre).

## 6. Concurrencia e idempotencia

| Situación | Mecanismo |
|---|---|
| Dos webhooks a la vez del mismo remitente nuevo | `INSERT … ON CONFLICT` sobre `(tenant_id, connection_id, external_id)`; quien pierde relee la identidad ganadora. Si había creado un contacto en su misma transacción y pierde, lo **borra en esa transacción** (nadie lo vio) y usa el ganador. Resultado: 1 contacto, 1 identidad. |
| Mismo teléfono por WhatsApp y por la creación manual de un agente a la vez | Índice único parcial `(tenant_id, phone)`; el que pierde recibe el contacto ganador (ingesta) o 409 (agente). |
| Mismo número en dos conexiones de WhatsApp a la vez | Dos identidades, **un** contacto: la coincidencia por `MatchPhone` bloquea la fila del contacto con `FOR UPDATE` antes de decidir. |
| Dos agentes editan el mismo contacto | `version` + `If-Match` → 409. |
| Dos admins borran o restauran a la vez | Operación idempotente sobre `deleted_at` con `UPDATE … WHERE deleted_at IS [NOT] NULL`; el segundo recibe el estado ya aplicado (204), no un error. Un solo evento de historial. |
| Bloquear a la vez que entra un mensaje | `ResolveByIdentity` toma un bloqueo de fila del contacto (`FOR NO KEY UPDATE`) y `block` también: se serializan, y el mensaje se decide según el estado confirmado. |
| Mensaje entrante mientras un admin elimina los datos personales | `erase` toma el bloqueo de fila del contacto: o el mensaje entra antes (y luego se borra su identidad) o después. Si `ResolveByIdentity` despierta y el contacto ya está anonimizado, **repite la resolución una vez**: ya no hay identidad y crea un contacto nuevo. Nunca devuelve un contacto anonimizado ni deja una identidad apuntando a él. |
| Reintentos de la ingesta | `ResolveByIdentity` es idempotente: repetirlo devuelve el mismo contacto e identidad. |

Ninguna garantía depende de mutex de Go ni de Redis. Cada fila de esta tabla lleva un test de concurrencia (§11).

## 7. Contratos

### API (OpenAPI, `contracts/openapi/paths/contacts.yaml`)
Todas bajo `/api/v1`, sesión + empresa activa, problem+json con `code`, `Cache-Control: no-store`. Escrituras con CSRF. Un contacto borrado responde 404 a quien no tiene `contacts.delete` en **todas** las rutas (también `block`, `unblock` y notas); quien lo tiene puede ver, restaurar y borrar sus notas, pero no editar, bloquear ni añadir notas hasta restaurarlo (409 `contact_deleted`).

| Método y ruta | Permiso | Éxito | Errores |
|---|---|---|---|
| `GET /contacts?q=&blocked=&deleted=&sort=&cursor=&limit=` | `contacts.read` (`deleted=true` exige `contacts.delete`) | 200 `{ items: ContactSummary[], next_cursor }` | 403, 422 |
| `POST /contacts` | `contacts.write` | 201 `Contact` + `ETag` | 403, 409 `duplicate_contact` / `duplicate_deleted_contact`, 422, 429 |
| `GET /contacts/{id}` | `contacts.read` | 200 `Contact` + `ETag` | 404 |
| `PATCH /contacts/{id}` (`If-Match`) | `contacts.write` | 200 `Contact` | 404, 409 `version_conflict` / `duplicate_*`, 422, 428 `precondition_required` |
| `POST /contacts/{id}/block` `{ reason? }` | `contacts.block` | 200 `Contact` | 404, 422 (motivo largo o contacto anonimizado) |
| `POST /contacts/{id}/unblock` | `contacts.block` | 200 `Contact` | 404 |
| `DELETE /contacts/{id}` | `contacts.delete` | 204 (idempotente) | 404 |
| `POST /contacts/{id}/restore` | `contacts.delete` | 200 `Contact` | 404, 409 `contact_erased`, 409 `duplicate_contact` (si otro contacto tomó ese email/teléfono, imposible por §5.7; se declara por defensa) |
| `POST /contacts/{id}/erase` `{ confirm: true }` | `contacts.erase` | 204 | 404, 422 |
| `GET /contacts/{id}/notes?cursor=` | `contacts.read` | 200 `{ items: ContactNote[], next_cursor }` | 404 |
| `POST /contacts/{id}/notes` `{ body }` | `contacts.write` | 201 `ContactNote` | 404, 409 `contact_deleted` (borrado o anonimizado), 422, 429 |
| `PATCH /contacts/{id}/notes/{note_id}` `{ body }` | autor | 200 `ContactNote` | 403, 404, 422 |
| `DELETE /contacts/{id}/notes/{note_id}` | autor o `contacts.delete` | 204 | 403, 404 |
| `GET /contacts/{id}/history?cursor=` | `contacts.read` | 200 `{ items: ContactEvent[], next_cursor }` | 404 |

Esquemas:
- `ContactSummary`: `id`, `name` (nullable), `email`, `phone`, `blocked` (bool), `deleted` (bool, solo en la vista de eliminados), `created_at`.
- `Contact`: lo anterior + `version`, `blocked_at`, `blocked_by` (`{user_id, display_name}`), `block_reason`, `erased` (bool), `identities: ContactIdentity[]`, `updated_at`.
- `ContactIdentity`: `id`, `connection_id`, `provider`, `connection_label`, `external_id`, `created_at` (provider y etiqueta vienen de la 0008, §8.4).
- `ContactNote`: `id`, `body`, `author` (`{user_id, display_name}`), `created_at`, `edited_at`.
- `ContactEvent`: `id`, `kind` (`created`\|`updated`\|`blocked`\|`unblocked`\|`deleted`\|`restored`\|`restored_by_message`\|`erased`), `fields` (nombres, solo en `updated`), `actor` (nullable: sistema), `created_at`.
- Listado: 50 por defecto, máximo 100; `sort` = `name` (por defecto; sin nombre al final) o `recent` (creados más recientemente); `q` mínimo 2 caracteres, "contiene" sin distinguir mayúsculas sobre nombre, email y teléfono (los dígitos del teléfono coinciden aunque `q` lleve espacios o guiones). El cursor es opaco y firmado, y no se acepta de otra empresa ni con otro orden (422 `invalid_cursor`).
- Rate limit: crear contactos y notas, 60 por minuto y persona (base de la 0002).

### API Go del módulo (paquete raíz `internal/modules/contacts`, para ingesta y conversaciones)
- `ResolveByIdentity(ctx, ResolveInput) (ResolveResult, error)` con `ResolveInput{ConnectionID, ExternalID, ProfileName, MatchPhone, MatchEmail}` y `ResolveResult{Contact, IdentityID, Created, Restored, Blocked}`.
- `IsBlocked(ctx, contactID) (bool, error)`.
- `Get(ctx, contactID) (Contact, error)` mínimo (id, nombre, bloqueado), sin datos personales innecesarios.
- Las tres exigen que el `ctx` ya esté dentro de `tx.WithTenant` (la transacción viaja en el `ctx`, como en el resto de módulos); sin transacción devuelven `tx.ErrNoTx`.

### Eventos
**Ninguno** de dominio ni de realtime (§2). Los consumidores consultan la API Go en su propia transacción. Cuando la 0011 o la 0012 necesiten reaccionar (p. ej. `ContactBlocked`), añaden la publicación en su spec.

## 8. Datos

### 8.1 Tablas (migración nueva, `db/migrations/`)
Todas con `tenant_id uuid NOT NULL`, RLS forzada y `UNIQUE (tenant_id, id)` para las FK compuestas. Ids UUIDv7 (ADR-0018).

**`contacts`**: `id`, `tenant_id` (FK a `tenants ON DELETE CASCADE`), `name text NULL`, `email text NULL`, `phone text NULL`, `version int NOT NULL DEFAULT 1`, `blocked_at timestamptz NULL`, `blocked_by uuid NULL`, `block_reason text NULL`, `deleted_at timestamptz NULL`, `deleted_by uuid NULL`, `erased_at timestamptz NULL`, `created_at`, `updated_at`, `created_by uuid NULL` (null = ingesta).
- `CHECK` de formato E.164, de longitudes y de que `email` ya está en minúsculas; `CHECK` de que `erased_at` implica `name`, `email`, `phone` y `blocked_at` nulos y `deleted_at` no nulo.
- Las columnas de persona (`blocked_by`, `deleted_by`, `created_by`, `author_user_id`, `actor_user_id`) llevan FK a `users ON DELETE RESTRICT`: `identity` hoy no borra usuarios, y así una nota o evento nunca pierde a su autor. Si algún día se borran usuarios, se decidirá en esa spec.
- `UNIQUE (tenant_id, email) WHERE email IS NOT NULL` y `UNIQUE (tenant_id, phone) WHERE phone IS NOT NULL`.
- Índices de listado: `(tenant_id, lower(name) NULLS LAST, id)` y `(tenant_id, created_at DESC, id)`, ambos `WHERE deleted_at IS NULL`; y uno por `(tenant_id, deleted_at)` para "Eliminados".
- Búsqueda: "contiene" con `LIKE` sobre `lower(name)`, `email` y `phone`, acotada por el índice de `tenant_id`. **Sin índices trigram**: con RLS el planificador no usa un índice para un operador que no es `leakproof` (`LIKE` no lo es; comprobado con el rol `omni_app`), así que no servirían y solo costarían escrituras. Medido: 5 ms con 10.000 contactos de la empresa. Si una empresa llega a cientos de miles, hará falta una ADR (función de búsqueda `SECURITY DEFINER` que filtre por tenant, o búsqueda por prefijo con `starts_with`, que sí es `leakproof`).

**`contact_identities`**: `id`, `tenant_id`, `contact_id`, `connection_id`, `external_id text NOT NULL CHECK (char_length(external_id) BETWEEN 1 AND 255)`, `created_at`.
- `UNIQUE (tenant_id, connection_id, external_id)`.
- `FOREIGN KEY (tenant_id, contact_id) → contacts (tenant_id, id)` y `FOREIGN KEY (tenant_id, connection_id) → channel_connections (tenant_id, id) ON DELETE RESTRICT` (tabla de la 0008).
- Índice `(tenant_id, contact_id)`.
- `external_id` ya viene normalizado por el adaptador del canal; este módulo no lo interpreta.

**`contact_notes`**: `id`, `tenant_id`, `contact_id`, `author_user_id uuid NOT NULL`, `body text NOT NULL` (1–5.000), `created_at`, `edited_at NULL`. FK compuesta a `contacts`. Índice `(tenant_id, contact_id, created_at DESC, id)`. El autor es el **usuario** (global), así que la nota conserva autor aunque su membresía se borre.

**`contact_events`**: `id`, `tenant_id`, `contact_id`, `kind` (lista cerrada), `fields text[] NULL`, `actor_user_id uuid NULL`, `created_at`. Solo `INSERT` (el rol de aplicación no puede `UPDATE` ni `DELETE`). FK compuesta. Índice `(tenant_id, contact_id, created_at DESC, id)`.

### 8.2 Retención
- Contactos, identidades, notas y eventos: indefinida mientras el contacto exista. El borrado lógico no purga. Las notas e identidades de un contacto anonimizado se borran en el acto; el evento `erased` y los anteriores (solo nombres de campo) se conservan.
- La retención de mensajes es de la 0012 (pregunta abierta 3 de la 0000).

### 8.3 Referencia Chatwoot y mejoras
| Concepto | Chatwoot (tabla/campo @ v4.11.2) | omni | Por qué cambia |
|---|---|---|---|
| Unicidad de email | `uniq_email_per_account_contact` sensible a mayúsculas; `lower(email)` solo índice normal | `email` guardado ya en minúsculas con único parcial por empresa | Sin duplicados por carrera ni por mayúsculas |
| Unicidad de teléfono | Ninguna en BD (solo validación Ruby) | Único parcial `(tenant_id, phone)` en E.164 | Misma persona por dos vías = un contacto |
| Nombre | `name`, `middle_name`, `last_name` con valores inventados en visitantes | Un `name` opcional | Menos campos; sin nombres falsos |
| Identidad por canal | `contact_inboxes` por **inbox**, sin `account_id`, reasigna en silencio | `contact_identities` por **conexión**, con `tenant_id` y FK compuestas, sin reasignar | RLS directa; cambiar el inbox de una conexión no rompe identidades (DOMAIN_MODEL §4) |
| Bloqueo | `contacts.blocked` bool; "mute" resuelve la conversación; cada canal lo aplica a su manera | `blocked_at`, `blocked_by`, `block_reason`; comprobación única en ingesta con `IsBlocked` | Quién, cuándo y por qué; una sola regla |
| Borrado | `destroy!` + `destroy_async`, sin FKs; solo admin; se rechaza si está en línea | Borrado lógico (`deleted_at`) con restauración; restauración automática si escribe | Se conserva el historial; sin cascadas a medias |
| Petición legal de supresión | No existe | `erase`: anonimiza, borra identidades y notas, conserva el `id` | RGPD; sin romper conversaciones ni reportes |
| Notas | `notes` con `account_id` por callback, `user_id` opcional, sin FK | `contact_notes` con `tenant_id`, FK, autor obligatorio, marca de edición | Integridad y autoría |
| Historial de cambios | No hay (solo eventos de webhook con valores) | `contact_events` solo con nombres de campo | Trazabilidad sin copiar datos personales |
| Permisos | Cualquier agente edita; admin borra | Bloquear: supervisor y admin; borrar y anonimizar: admin | El bloqueo y el borrado afectan a toda la operación |
| Listado | Offset de 15 por página | Cursor de 50; búsqueda "contiene" | Estable y rápido con muchos contactos |

Fuente: [chatwoot-contacts.md](../../docs/research/chatwoot-contacts.md), [chatwoot-data-model.md](../../docs/research/chatwoot-data-model.md) §2.3 y F5, F8, F9.

### 8.4 Lo que esta spec necesita de la 0008 (`ChannelConnection`)
No se define aquí; se anota para que la 0008 lo cubra o lo discuta:
1. Una tabla `channel_connections` con `id uuid`, `tenant_id` y `UNIQUE (tenant_id, id)` (para la FK compuesta de §8.1).
2. Un `provider` (`whatsapp`, `telegram`, `webchat`, `email`, `simulator`) y una **etiqueta legible** para mostrar en la ficha ("WhatsApp +34 600…", "Bot de soporte").
3. Un estado activa/desconectada. **Desconectar o dar de baja una conexión nunca borra** ni modifica sus identidades: las identidades siguen vivas para el historial. Por eso la FK es `ON DELETE RESTRICT`; si la 0008 permite borrar conexiones, debe hacerlo de forma lógica.
4. Una consulta pública en el paquete raíz de `integrations` (o el módulo que resulte dueño) para obtener `provider` y etiqueta de un conjunto de ids de conexión, dentro de la misma transacción y empresa. Esta spec la usa para rellenar `ContactIdentity` en la ficha.

### 8.5 Obligaciones que esta spec deja a otras
- **0010 (ingesta):** llamar a `ResolveByIdentity` con la conexión validada; descartar si `Blocked`; contar la métrica `omni_contact_blocked_dropped_total{provider}` sin contenido; no registrar teléfonos, emails ni nombres en logs.
- **0011 (conversaciones):** al bloquear o borrar un contacto, resolver sus conversaciones activas (consultando `IsBlocked` al reabrir o mediante la publicación que añada entonces); impedir crear conversación saliente con un contacto bloqueado (`contact_blocked`); ofrecer la consulta "conversaciones de un contacto".
- **0012 (mensajería):** vaciar contenido y adjuntos de los contactos con `erased_at` (job de reconciliación periódico o el consumidor que defina), y decidir la retención general.
- **0025 (fusión):** añade el evento `merged` a `contact_events`; es la única operación que podrá mover identidades entre contactos.
- **0024 y 0031:** añaden columnas (atributos) y búsqueda global sobre esta tabla sin cambiar las constraints de §8.1.

## 9. UX

Principios de [UX_PRINCIPLES.md](../../docs/design/UX_PRINCIPLES.md): teclado primero, el estado siempre visible, deshacer o confirmar en lo destructivo. Componentes de shadcn en `packages/ui`; todo texto por i18n (es/en).

- **Ruta `/contacts`**: tabla con nombre (o teléfono/email/"Contacto sin nombre"), email, teléfono, marca de bloqueado. Buscador arriba (`/` lo enfoca), orden Nombre/Recientes, filtro "Bloqueados". Pestaña **Eliminados** solo para admin con botón Restaurar. Carga infinita con el cursor.
- **Ruta `/contacts/:id`**: ficha con datos editables (guardar con Enter; conflicto de versión → aviso con "ver cambios"), bloque **Identidades** (canal, etiqueta de conexión, id externo), **Notas** (añadir con `Ctrl/Cmd+Enter`, editar y borrar según permiso) e **Historial**.
- **Acciones** (según rol): Bloquear (diálogo con motivo opcional), Desbloquear, Borrar (confirmación sencilla, dice que se puede restaurar), Eliminar datos personales (diálogo aparte con aviso de irreversible y confirmación escribiendo el nombre; si no tiene nombre, escribiendo "ELIMINAR"/"DELETE").
- **Estados**: cargando (esqueletos), vacío ("Aún no hay contactos: aparecerán cuando alguien escriba o créalos a mano"), sin resultados, error con reintento, sin permiso (acciones ocultas, no desactivadas sin explicación).
- **Errores de duplicado**: el 409 muestra "Ya existe un contacto con este email" con enlace a él.
- **Navegación**: entrada "Contactos" en el shell de la 0006. El panel dentro de la bandeja es de la 0015.

## 10. Observabilidad y auditoría

- Logs estructurados con `tenant_id`, `contact_id` y acción. **Nunca** nombre, email, teléfono, nota, motivo de bloqueo ni `external_id`.
- Métricas: `omni_contacts_resolved_total{result="found|created|restored|blocked"}`, `omni_contacts_duplicate_conflicts_total{source="api|ingest"}`, latencia de `ResolveByIdentity`.
- Spans: `contacts.resolve`, `contacts.erase`.
- Auditoría: el historial del contacto (§5.11). Las acciones sensibles (`block`, `delete`, `restore`, `erase`) también van al log de seguridad con actor y `contact_id`, sin datos personales.

## 11. Tests

- **Unitarios (Go):** normalizar email (mayúsculas, espacios, inválidos, largo) y teléfono (separadores, sin `+`, longitud, ceros); permisos por rol; reglas de nota (autor/admin); decisión de `ResolveByIdentity` con repositorio falso (encontrada, por pista, nueva, restaurada, bloqueada, anonimizada); cursor (firma, otra empresa); el dominio de bloqueo y anonimización.
- **Integración (Testcontainers, `make test-int`):** CRUD completo con `If-Match`; 409 de duplicados (email con mayúsculas distintas, teléfono con separadores, existente borrado); borrar → desaparece de la lista y de `GET` para agente (404), aparece en "Eliminados" para admin; restaurar; `erase` deja `name/email/phone` nulos, sin identidades ni notas y conserva `id` y eventos; restaurar anonimizado → 409; `ResolveByIdentity` con un mensaje de un contacto borrado lo restaura, uno bloqueado no; búsqueda "contiene" con y sin separadores en el teléfono; historial sin valores; RLS: tablas con política y rol de aplicación sin `UPDATE`/`DELETE` en `contact_events`; FK compuestas (identidad con conexión de otra empresa → error de BD).
- **Concurrencia (`/concurrency-test`)**, contra PostgreSQL real, una por fila de §6:
  - 20 `ResolveByIdentity` simultáneos con la misma identidad nueva → 1 contacto, 1 identidad, mismo resultado en todos.
  - 20 simultáneos con la misma identidad y `MatchPhone` de un contacto manual → el contacto manual, 1 identidad.
  - Mismo teléfono por dos conexiones a la vez → 1 contacto, 2 identidades.
  - Crear el mismo email por API en paralelo (10) → 1 creado, 9 × 409.
  - 2 `PATCH` con la misma versión → 1 × 200, 1 × 409.
  - 10 `DELETE` simultáneos → 1 solo evento `deleted`.
  - Bloquear a la vez que entra un mensaje: nunca queda un contacto bloqueado con un mensaje aceptado después de la confirmación del bloqueo (con `FOR SHARE`).
  - `erase` a la vez que `ResolveByIdentity` → ninguna identidad apunta a un contacto anonimizado.
- **Aislamiento de tenant (cada endpoint y consulta):** el admin de A no ve, edita, bloquea, borra, restaura, anonimiza ni lee notas e historial de contactos de B (ni adivinando ids; siempre 404); un cursor de B no sirve en A; la ficha de A nunca muestra una identidad cuya conexión sea de B; `ResolveByIdentity` con una conexión de otra empresa en el `ctx` falla; la búsqueda no devuelve filas de B.
- **Suite de aislamiento (`tests/isolation`, spec 0005):** declarar en el registro del módulo las operaciones `listContacts`, `createContact`, `getContact`, `updateContact`, `blockContact`, `unblockContact`, `deleteContact`, `restoreContact`, `eraseContact`, `listContactNotes`, `createContactNote`, `updateContactNote`, `deleteContactNote`, `listContactHistory` (ninguna recibe referencia a empresa) y las tablas `contacts`, `contact_identities`, `contact_notes`, `contact_events` con datos de B sembrados. Sin jobs que declarar. Se añade el caso de §9 de MULTITENANCY_SECURITY "identidad de otro tenant con el mismo id externo no colisiona".
- **Logs:** un test comprueba que los casos de §11 no dejan nombre, email, teléfono, notas ni `external_id` en la salida.
- **Frontend (Vitest + MSW):** casos de uso con puertos falsos; la tabla (estados vacío, error, sin resultados, cursor); ocultar acciones según rol; conflicto de versión; diálogo de anonimizar exige confirmación; i18n es/en sin claves faltantes.
- **E2E (Playwright):** admin crea un contacto, lo edita, añade una nota, lo bloquea, lo borra, lo ve en "Eliminados" y lo restaura; un agente no ve las acciones de bloquear ni borrar.

## 12. Criterios de aceptación

- [x] Dados 20 llamadas simultáneas a `ResolveByIdentity` con la misma identidad nueva, entonces hay 1 contacto y 1 identidad.
- [x] Dado un contacto con email `Ana@Example.com`, cuando otro agente crea `ana@example.com`, entonces recibe 409 `duplicate_contact` con el id del existente.
- [x] Dado un teléfono `+34 600-123-456`, entonces se guarda como `+34600123456`; sin `+`, 422.
- [x] Dado un contacto borrado, cuando alguien sin `contacts.delete` pide su ficha, entonces recibe 404; cuando un admin lo restaura, vuelve a las listas con su historial.
- [x] Dado un contacto borrado no bloqueado, cuando llega un mensaje de su identidad, entonces se restaura solo y el historial lo anota; si estaba bloqueado, sigue borrado y la ingesta lo descarta.
- [x] Dado un contacto bloqueado, cuando entra un mensaje, entonces `ResolveByIdentity` devuelve `Blocked = true` y no cambia nada más, e `IsBlocked` devuelve `true` para que 0011 y 0025 impidan iniciar una conversación (esas specs lo aplican y lo prueban).
- [x] Dado un admin que elimina los datos personales de un contacto, entonces `name`, `email`, `phone`, notas e identidades desaparecen, el `id` y el historial (solo nombres de campo) se conservan y no se puede restaurar.
- [x] Dado un contacto anonimizado, cuando el mismo número escribe de nuevo, entonces se crea un contacto distinto.
- [x] Dados dos `PATCH` con la misma `version`, entonces uno responde 200 y el otro 409 `version_conflict`.
- [x] Dado un agente, entonces no puede bloquear, borrar ni anonimizar (403); un supervisor puede bloquear pero no borrar.
- [x] Dada una nota, entonces solo su autor la edita y la borra su autor o un admin.
- [x] Dado un usuario de la empresa A, entonces ningún endpoint, búsqueda, cursor ni ficha devuelve datos de la B, y la identidad no puede apuntar a una conexión de otra empresa.
- [x] Los logs de los tests no contienen nombres, emails, teléfonos, notas ni ids externos.
- [x] La página Contactos funciona en es y en en, con estados de carga, vacío, error y sin permiso.
- [x] `make check` y `make test-int` pasan, y la suite de aislamiento tiene declaradas las operaciones y tablas de §11.

## 13. Rollout

- Migración nueva, sin datos previos. Sin feature flag: la página y la API están disponibles al desplegar.
- Depende de que la 0008 (conexiones) esté implementada: la FK a `channel_connections` y la consulta de §8.4 existen antes de empezar. Si la 0008 se retrasa, la migración de `contact_identities` espera; el resto de tablas no depende de ella.
- Datos de desarrollo: unos pocos contactos de ejemplo en la empresa demo. **No implementado**: el repo no tiene mecanismo de semillas de desarrollo; queda para una tarea general de seed.
- Sin compatibilidad hacia atrás que cuidar: no existía nada.

## 14. Clarificaciones

- P: ¿Borrar un contacto es lógico o real? → R: **Borrado lógico; los datos se conservan.** (Diego, 2026-12-08; no se vuelve a preguntar)
- P: ¿Qué pasa si un contacto pide legalmente que eliminen sus datos? → R: **Acción aparte de admin, "Eliminar datos personales"**: irreversible, anonimiza, borra identidades y notas, conserva el `id`, sin hash; los mensajes los vacía la 0012. (Diego, 2026-12-11)
- P: ¿Qué pasa si un contacto borrado vuelve a escribir? → R: **Se restaura solo** con marca en el historial; si estaba bloqueado, no. Un borrado sigue ocupando su email y teléfono (409 al duplicar). Un anonimizado se crea de nuevo como contacto distinto. (Diego, 2026-12-11)
- P: ¿Qué campos tiene la ficha? → R: **`name` opcional, email y teléfono.** Sin avatar, atributos, etiquetas ni tipo. El nombre de perfil del proveedor solo se usa si no hay nombre. (Diego, 2026-12-11)
- P: ¿Normalización y unicidad? → R: **Email recortado y en minúsculas; teléfono en E.164 por expresión regular, sin librería ni ADR; único por empresa; conflicto → 409 con el contacto existente.** (Diego, 2026-12-11)
- P: ¿Quién crea las identidades y cómo se unen? → R: **Solo la ingesta (y la 0025); find-or-create atómico; nunca se reasignan en silencio; se une por teléfono en WhatsApp y por email en email, nunca por nombre ni en Telegram o widget.** (Diego, 2026-12-11)
- P: ¿Permisos? → R: **Todos ven, crean, editan y escriben notas; bloquean supervisor y admin; borran, restauran y anonimizan solo admin.** (Diego, 2026-12-11)
- P: ¿Cómo funciona el bloqueo? → R: **Autor, fecha y motivo opcional (≤ 500); la ingesta descarta y suma una métrica sin contenido; un agente no inicia conversación con un bloqueado; la 0011 resolverá sus conversaciones activas.** (Diego, 2026-12-11)
- P: ¿Notas? → R: **Texto plano ≤ 5.000; edita el autor; borra autor o admin; borrado real.** (Diego, 2026-12-11)
- P: ¿Qué es el "historial"? → R: **Historial de cambios del contacto, solo nombres de campo**; las conversaciones del contacto llegan con 0011 y 0015. (Diego, 2026-12-11)
- P: ¿Listado y búsqueda? → R: **Cursor de 50; búsqueda "contiene" (sin `pg_trgm`, ver §8.1); filtro bloqueados; pestaña Eliminados para admin.** (Diego, 2026-12-11)
- P: ¿Concurrencia de edición? → R: **`version` + `If-Match`; los índices únicos arbitran las creaciones simultáneas.** (Diego, 2026-12-11)
- P: ¿Eventos? → R: **Ninguno**; ingesta y conversaciones consultan la API Go del módulo. (Diego, 2026-12-11)
- P: ¿Pantallas? → R: **Una página Contactos sencilla en el dashboard** (shadcn, es/en); el panel de la bandeja es de la 0015. (Diego, 2026-12-11)
- P: ¿Borrar un contacto con conversaciones abiertas? → R: **Se permite**; el contacto se oculta y la 0011 resuelve sus conversaciones activas. (Diego, 2026-12-11, `/clarify`)
- P: ¿Eliminar datos personales de un contacto bloqueado? → R: **Se permite** y el bloqueo se pierde junto con las identidades; sin hash del número. (Diego, 2026-12-11, `/clarify`)

## 15. Preguntas abiertas
1. **Copias de seguridad tras anonimizar**: los backups de BD conservarán los datos hasta que caduquen. Cuánto retenerlos y cómo avisarlo en la guía legal → spec 0034 (`self-hosted-production`) y 0035.
2. **Vaciado de mensajes de anonimizados**: mecanismo exacto (job periódico o publicación al anonimizar) → spec 0012.
3. **Teléfonos sin `+`** que escriben los agentes: hoy es 422. Si molesta en uso real, se puede añadir un país por defecto de la empresa en una spec posterior.
4. **Duplicados por la ingesta con pistas de email falsificadas** (un correo con `From` falso se asocia al contacto real): riesgo aceptado porque el remitente no ve nada; revisar en la 0022 (email).
