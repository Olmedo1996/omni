# 0007 · Plan técnico

Spec: [spec.md](spec.md) · ADRs: 0003, 0004, 0006, 0008, 0016, 0017, 0018, 0022, 0023, 0036, 0037, 0038 · Fecha: 2026-12-11

## 1. Enfoque

Orden de dentro hacia fuera, como en la 0004: contrato → permisos en `tenancy` → migración y consultas → dominio puro (normalización y reglas) → módulo `contacts` con su API Go (`ResolveByIdentity`, la pieza que más importa a las specs siguientes) → casos de uso y handlers de gestión → registro de aislamiento → frontend contra los mocks MSW. Nada que no pida la spec: sin eventos, sin etiquetas, sin fusión. **El contrato, su registro de aislamiento y los handlers van en la misma tarea**: `make check` lee el contrato y exige que cada operación esté declarada en `tests/isolation`, así que no se puede añadir todo el contrato en una tarea y las declaraciones en otra.

Conceptos nuevos (para Diego):
- **Índice único parcial**: `UNIQUE (tenant_id, email) WHERE email IS NOT NULL` hace que PostgreSQL rechace dos contactos con el mismo email en una empresa, pero deja muchos con email vacío. Es el árbitro de las carreras: no hace falta ningún mutex en Go.
- **`INSERT … ON CONFLICT DO NOTHING` + releer**: intento insertar; si ya existía (otro lo insertó antes), no falla y simplemente leo el ganador. Así "buscar o crear" es seguro con 20 peticiones a la vez.
- **Bloqueos de fila** (`FOR NO KEY UPDATE`, `FOR SHARE`): `FOR NO KEY UPDATE` = "nadie más modifica esta fila hasta que yo acabe, pero otros pueden seguir añadiendo filas que la referencian (notas, eventos)". `FOR SHARE` = "puedo leerla con la garantía de que nadie la cambia, y otros lectores también". Regla de oro: **nunca** tomar `FOR SHARE` y luego hacer `UPDATE` de esa fila en la misma transacción, porque dos transacciones que lo hagan a la vez se bloquean mutuamente (deadlock). Si puede haber escritura, se toma directamente `FOR NO KEY UPDATE`.
- **Savepoint**: un punto de retorno dentro de una transacción. Si algo falla (por ejemplo un `UNIQUE`), se deshace hasta el savepoint y la transacción sigue viva; sin él, PostgreSQL deja la transacción abortada y rechaza cualquier consulta posterior.
- **Paginación por cursor (keyset)**: en vez de "página 3" (que salta filas si alguien inserta), la respuesta lleva un marcador con el último elemento visto y la siguiente consulta pide "los que vienen después de este". Es estable y usa índice.
- **`pg_trgm`**: extensión de PostgreSQL que trocea los textos en tríos de letras para que `ILIKE '%ana%'` use un índice GIN en vez de leer toda la tabla.
- **Anonimizar**: `UPDATE` que sustituye datos personales por `NULL`, borrando además las filas dependientes, dentro de una sola transacción.

## 2. Dependencias nuevas

Ninguna librería. Una extensión de PostgreSQL, `pg_trgm`, que viene en la imagen oficial y es "trusted" (se puede crear sin ser superusuario), igual que `citext` en la migración de la 0003 (`CREATE EXTENSION IF NOT EXISTS`).

**Verificar al implementar** (no comprobado al escribir el plan):
1. Que `pg_trgm` se crea con el usuario de migraciones de Testcontainers y de `docker compose`.
2. Que la política de privilegios por defecto de la 0002 permite quitar `UPDATE` y `DELETE` sobre `contact_events` al rol `omni_app` con un `REVOKE` explícito en la migración, y que el test de esquema no se queja.
3. El nombre real y la firma de `identity.UsersByIDsTx` (la 0004 la creó para nombres de miembros).
4. Si hay una clave en `config` adecuada para firmar cursores (se propone la de las sesiones, `AUTH_SECRET`, derivando una subclave con HMAC y una etiqueta fija `contacts.cursor`).
5. Cómo registra el shell de la 0006 las entradas de navegación (para "Contactos").
6. Que `oapi-codegen` modo strict permite devolver `ETag` y leer `If-Match`. **No hay precedente en el repo**: `PATCH /tenant` manda `version` en el cuerpo y no existe `If-Match`, `ETag` ni 428. T1 lo resuelve antes de nada (helper en `platform/httpx`).
7. Que las consultas con `ILIKE` usan los índices trigram **con RLS activa y con el rol `omni_app`** (los operadores no `leakproof` pueden impedirlo).
8. Que la 0008 expone `UNIQUE (tenant_id, id)` en `channel_connections` y una función pública de consulta de `provider` y etiqueta (si no, T5a usa un fake y T6 espera).

## 3. Contrato (T1)

`contracts/openapi/paths/contacts.yaml`, `schemas/contacts.yaml` (tag `contacts`), con las rutas y esquemas de spec §7. Detalles:
- `ETag: "<version>"` en `GET`/`POST`/`PATCH` de `Contact`; `If-Match` obligatorio en `PATCH` (falta → 428 `precondition_required`; distinto → 409 `version_conflict`). **Primera vez que se implementa** (ADR-0022): T1 añade un helper reutilizable en `platform/httpx` (leer `If-Match` con formato `"<n>"`, escribir `ETag`) y el parámetro de cabecera en el contrato; el parser de la suite de aislamiento solo lee path y query, así que lo ignora. Migrar `PATCH /tenant` a este mismo mecanismo es una decisión aparte, no una contradicción.
- `block`, `unblock`, `delete`, `restore` **no** piden `If-Match`: son idempotentes por estado y el estado ya lo resuelve el servidor; sí suben `version`.
- Códigos 409 declarados como respuestas con `code`: `duplicate_contact` (con `existing_contact_id`), `duplicate_deleted_contact`, `version_conflict`, `contact_erased`.
- `GET /contacts` parámetros `q` (mín. 2), `blocked`, `deleted`, `sort` (`name`\|`recent`), `cursor`, `limit` (1–100, 50).
- Handlers en `internal/modules/contacts/adapters/http/oapi.gen.go` con el mismo `cfg.yaml` que tenancy. `make gen`.
- **El contrato se añade por trozos**, cada uno con sus handlers y su declaración en `tests/isolation/contacts.go`: T7a (crear, ver, editar), T7b (listar), T8 (bloquear, desbloquear, borrar, restaurar, anonimizar), T9 (notas e historial). El frontend (T11) empieza cuando el contrato está completo.
- Todas son rutas de sesión + empresa: el CSRF completo ya cubre las escrituras; no se añade nada a `publicAuthRoutes`.

## 4. Permisos (T2)

La 0004 dejó la matriz en `internal/modules/tenancy/domain/role.go` y los permisos exportados en `tenancy.go`. T2 añade `contacts.read`, `contacts.write`, `contacts.block`, `contacts.delete`, `contacts.erase` con la matriz de spec §3, los exporta como `tenancy.PermContactsRead…` y amplía el test de la matriz. Es el único cambio en `tenancy`. `contacts` llama `tenancy.Authorize(ctx, perm)`; "autor de la nota" y "borrar nota ajena" se resuelven en `contacts`: autor, o `contacts.delete`.

## 5. Datos (T3)

**Dos migraciones** (skill `/db-migration`, plantilla RLS en las cuatro tablas):
- **T3a** `migrations/<ts>_create_contacts_tables.sql`: `contacts`, `contact_notes`, `contact_events` y `pg_trgm`. Sin dependencias: se puede hacer ya.
- **T3b** `migrations/<ts>_create_contact_identities.sql`: solo `contact_identities`. Su timestamp debe ser posterior al de `channel_connections` de la 0008, que tiene que estar en `main`.

```sql
CREATE EXTENSION IF NOT EXISTS pg_trgm;
-- contacts, contact_identities, contact_notes, contact_events (spec §8.1)
REVOKE UPDATE, DELETE ON contact_events FROM omni_app;  -- append-only
```

Detalles que fija el plan:
- `contacts`: `CHECK (phone ~ '^\+[1-9][0-9]{1,14}$')`, `CHECK (email = lower(email) AND char_length(email) <= 254)` (el email es ASCII, spec §5.2, así que `lower` de Go y de PostgreSQL coinciden), `CHECK (name IS NULL OR char_length(name) BETWEEN 1 AND 200)`, `CHECK (erased_at IS NULL OR (name IS NULL AND email IS NULL AND phone IS NULL AND deleted_at IS NOT NULL AND blocked_at IS NULL))`, `CHECK ((blocked_at IS NULL) = (blocked_by IS NULL))` (sin riesgo: `blocked_by` es FK `RESTRICT` y no pasa a nulo). `tenant_id` con FK a `tenants ON DELETE CASCADE`; la cascada la ejecuta el propietario de la tabla, así que no choca con el `REVOKE DELETE` de `contact_events` para `omni_app`. Columnas de persona con FK a `users ON DELETE RESTRICT`.
- `contact_identities.external_id`: `CHECK (char_length(external_id) BETWEEN 1 AND 255)`.
- Índices de listado: `contacts_by_name (tenant_id, (name IS NULL), (lower(name) COLLATE "C"), id) WHERE deleted_at IS NULL`, `contacts_by_created (tenant_id, created_at DESC, id) WHERE deleted_at IS NULL`, `contacts_deleted (tenant_id, deleted_at DESC, id) WHERE deleted_at IS NOT NULL`. Búsqueda: **sin índices trigram** (resultado de T7b: con RLS, `LIKE` no es `leakproof` y el planificador no usa el índice con el rol `omni_app`; la `EXPLAIN` lo confirma). El `tenant_id` lo filtra RLS; como RLS añade `tenant_id = …` a cada consulta, el plan de ejecución se comprueba con `EXPLAIN` en un test de integración con 10.000 filas, **con el rol `omni_app` real y dentro de `tx.WithTenant`** (con RLS, los operadores no `leakproof` como `ILIKE` pueden impedir usar el índice). No debe hacer escaneo secuencial de toda la tabla en una búsqueda de ≥ 3 caracteres; con 2 se acepta. Si no usa el índice, alternativa: índices compuestos `(tenant_id, …)` con `btree_gin`, o `lower(x) LIKE` con la columna ya normalizada.
- `contact_identities`: FK compuestas a `contacts (tenant_id, id)` y `channel_connections (tenant_id, id) ON DELETE RESTRICT`; `UNIQUE (tenant_id, connection_id, external_id)`.
- Consultas sqlc en `db/queries/contacts/{contacts,identities,notes,events}.sql`; entrada nueva en `sqlc.yaml` con `out: internal/modules/contacts/adapters/postgres/sqlcgen`.
- `Down`: borra las tablas en orden inverso (la extensión se deja).

Consultas clave (todas dentro de `tx.WithTenant`):
- `GetContactForUpdate(id)` = `SELECT … FOR NO KEY UPDATE` (no se tocan columnas de clave, y así no se bloquean las altas de notas, eventos e identidades, que toman `FOR KEY SHARE` por la FK); `GetContactForShare(id)` = `FOR SHARE`, solo para lecturas puras (`IsBlocked`, `Get`).
- `FindIdentity(connection_id, external_id)`; `InsertIdentity … ON CONFLICT (tenant_id, connection_id, external_id) DO NOTHING RETURNING`.
- `FindContactByPhone/ByEmail … FOR NO KEY UPDATE` (incluye borrados).
- `InsertContact … ON CONFLICT DO NOTHING RETURNING` (sin objetivo: cubre ambos índices parciales, pero **no dice cuál chocó** y también ocultaría un choque de clave primaria; por eso, sin fila devuelta, se relee por las dos pistas, §6.1).
- `UpdateContact … WHERE id = $1 AND version = $2 RETURNING` (concurrencia optimista).
- `SoftDelete … WHERE id = $1 AND deleted_at IS NULL RETURNING`; `Restore … WHERE deleted_at IS NOT NULL AND erased_at IS NULL`.
- `ListContacts` con keyset. Orden por nombre: `ORDER BY (name IS NULL), lower(name) COLLATE "C", id`; el cursor lleva `{name_is_null, last_key, last_id}` y la condición se escribe en **dos ramas explícitas** (no se comparan filas con `NULL`, que siempre da falso y se saltaría o repetiría a los contactos sin nombre, muy comunes en WhatsApp). `COLLATE "C"` para que Go y PostgreSQL ordenen igual. Orden reciente: `(created_at, id) < …`; `q` con `ILIKE '%' || $q || '%'` sobre `lower(name)`, `email` y `phone` (para el teléfono se comparan solo los dígitos de `q`).

## 6. Módulo `contacts` · backend (T4–T9)

```text
internal/modules/contacts/
  contacts.go        API pública: Module, ResolveByIdentity, IsBlocked, Get (los permisos viven en tenancy)
  module.go          cableado; depende de identity (nombres) y tenancy (Authorize); RateLimits()
  domain/            email.go, phone.go (normalizar), contact.go (estado: block/unblock/delete/restore/erase como
                     funciones puras que devuelven el nuevo estado y el evento de historial), note.go,
                     cursor.go (codificar/decodificar firmado), errors.go
  app/               ports.go, resolve.go, create.go, update.go, get.go, list.go, block.go, delete.go, restore.go,
                     erase.go, notes.go, history.go, security_log.go, metrics.go
  adapters/postgres/ repos sqlc
  adapters/http/     handler.go (strict), errores de dominio → httpx.Error
```

- Skills obligatorias: `/new-module` en T5a y `/db-migration` en T3a/T3b.
- depguard (`/new-module`): bloques `contacts-internals` y `contacts-app-no-adapters`. Los módulos `identity` y `tenancy` se importan solo por su paquete raíz.
- `identity.UsersByIDsTx` da `display_name` para autores de notas y de eventos y para `blocked_by`, en la misma transacción.
- **La conexión**: `contacts` no importa `integrations`. Para rellenar `provider` y `connection_label` define el puerto `ConnectionLookup` (en `app/ports.go`) y `contacts.Module` lo recibe en `New(...)`; `bootstrap` lo implementa con la función pública de la 0008 (§8.4 de la spec). Hasta que la 0008 fije su nombre, T5a usa un fake; T6 y la ficha con identidades necesitan la función real.
- **Errores de PostgreSQL**: el repositorio traduce `*pgconn.PgError` a errores de dominio (`23505` → duplicado, `23503` de la conexión → `ErrConnectionNotInTenant`, que es un error de la ingesta y no un 500) y **no envuelve** el error original con `%w` en nada que llegue a un log: su `Detail` trae el email o teléfono ("Key (tenant_id, email)=(…, ana@x.com) already exists").

### 6.1 `ResolveByIdentity` (T6)

Firma: `ResolveByIdentity(ctx, in ResolveInput) (ResolveResult, error)`. La transacción viaja en el `ctx` (la abrió la ingesta con `tx.WithTenant`; sin ella → `tx.ErrNoTx`), igual que en `identity` y `tenancy`: no hay un segundo `pgx.Tx` que pueda apuntar a otra empresa. El tenant sale del `ctx`, nunca de `in`. Nivel de aislamiento: READ COMMITTED (el predeterminado); la relectura tras un conflicto lo necesita. Algoritmo, sin red:

1. **Validar entradas.** `external_id` de 1–255 caracteres (si no, `ErrInvalidExternalID`). Pistas `MatchPhone`/`MatchEmail` normalizadas; inválidas → vacías (spec §5.6). `ProfileName` recortado, truncado a 200 runas y descartado si queda vacío o con caracteres de control.
2. `FindIdentity(connection_id, external_id)` (lectura sin bloqueo).
   - **Hay identidad** → `GetContactForUpdate(identity.contact_id)` (`FOR NO KEY UPDATE`). Si al despertar el contacto tiene `erased_at` (un `erase` confirmó mientras esperábamos), **se repite desde el paso 2 una sola vez**: la identidad ya no existe y se crea un contacto nuevo. Nunca se devuelve un contacto anonimizado.
3. **No hay identidad**: con pista, `FindContactByPhone` y después `ByEmail` (`FOR NO KEY UPDATE`). Si las dos pistas apuntan a **contactos distintos** gana el teléfono (en la práctica WhatsApp solo manda teléfono y email solo email); se documenta y se prueba.
4. **Sigue sin contacto** → dentro de un **savepoint**: `InsertContact … ON CONFLICT DO NOTHING RETURNING` (sin evento todavía) y después `InsertIdentity … ON CONFLICT DO NOTHING RETURNING`.
   - Sin fila en el contacto (otro lo creó con esa pista): se **relee por las dos pistas** (teléfono, luego email) con `FOR NO KEY UPDATE`; si sigue sin aparecer, un único reintento del paso 3 y después `ErrConflictUnresolved` (error explícito, nunca un bucle ni un 500 mudo).
   - Sin fila en la identidad (otra transacción ganó la identidad): **rollback del savepoint** (se deshace el contacto recién insertado sin ningún `DELETE`; sirve con `omni_app`, que no puede borrar eventos) y se usa el contacto de la identidad ganadora (`FOR NO KEY UPDATE`, con la misma comprobación de `erased_at`).
   - Con fila en ambas: se escribe el evento `created` **después** de la identidad.
   - Si el contacto vino de una pista y la identidad se inserta sola, no hay savepoint que deshacer: solo se usa el ganador si la identidad perdió.
5. **Estado del contacto resuelto**: bloqueado → `Blocked = true` sin cambiar nada (si estaba borrado sigue borrado). Borrado y no bloqueado → `UPDATE contacts SET deleted_at = NULL … WHERE id = $1 AND deleted_at IS NOT NULL AND blocked_at IS NULL AND erased_at IS NULL RETURNING` + evento `restored_by_message` (`Restored = true`). Nombre vacío y `ProfileName` válido → `UPDATE name`. Todo bajo el bloqueo ya tomado: nunca hay `FOR SHARE` seguido de `UPDATE`.
6. Métricas `omni_contacts_resolved_total{result}`; sin PII en logs.

**Orden de bloqueo** (evita deadlocks): siempre se bloquea el **contacto antes de insertar sus hijos** (identidad, notas, eventos); `erase` bloquea el contacto y después borra sus identidades; `ResolveByIdentity` nunca mantiene bloqueados dos contactos a la vez (el del savepoint perdido se deshace antes de bloquear al ganador). Los mensajes de un mismo contacto se serializan por este bloqueo durante la transacción de ingesta; es aceptable porque su orden ya se serializa por conversación (0011) y los de contactos distintos no se esperan.

`IsBlocked(ctx, id)` y `Get(ctx, id)` son lecturas puras con `FOR SHARE`.

### 6.2 Gestión (T7–T9)

- **Autorización** al inicio de cada handler: `tenancy.Authorize`. Un contacto borrado se trata como inexistente (404) salvo para quien tiene `contacts.delete`.
- **Crear**: normalizar → `InsertContact … ON CONFLICT DO NOTHING RETURNING`; sin fila → buscar al existente por email o teléfono (el que choque) y devolver `duplicate_contact` (con id) o `duplicate_deleted_contact` (sin id). Evento `created`.
- **Editar** (`If-Match`): `GetContactForUpdate` → comprobar versión → aplicar cambios → `UpdateContact … WHERE version`, **dentro de un savepoint**: si un cambio de email/teléfono choca con el índice único (`23505`), se deshace el savepoint (la transacción sigue viva) y se lee al existente para devolver el 409 de duplicado. (`ON CONFLICT` solo vale para `INSERT`.) Test: dos `PATCH` distintos que ponen el mismo email nuevo a la vez → uno gana y el otro recibe 409. Evento `updated` con los nombres de campo realmente cambiados (si no cambia nada: no sube `version` ni crea evento, responde 200 igual).
- **Bloquear / desbloquear**: `GetContactForUpdate` → estado → `UPDATE`; idempotente (ya bloqueado → 200 sin evento). Un anonimizado no se puede bloquear (422). Un contacto borrado: 404 si no se tiene `contacts.delete`; con él, 409 `contact_deleted` (restaurar primero).
- **Borrar / restaurar**: `UPDATE … WHERE deleted_at IS [NOT] NULL RETURNING`; sin fila → ya estaba → 204 / 200 sin segundo evento. Restaurar un anonimizado → 409 `contact_erased`.
- **Anonimizar**: `GetContactForUpdate` → `UPDATE contacts SET name = NULL, email = NULL, phone = NULL, blocked_* = NULL, deleted_at = coalesce(deleted_at, now()), erased_at = now(), version = version + 1` → `DELETE FROM contact_notes WHERE contact_id` → `DELETE FROM contact_identities WHERE contact_id` → evento `erased`. Un solo commit. Ya anonimizado → 204 sin evento.
- **Notas**: autor = `Principal.UserID`; editar exige autor (si no, 403); borrar autor o `contacts.delete`. Un contacto borrado: sus notas se ven solo con `contacts.delete`; no se añaden notas a un borrado ni a un anonimizado (409 `contact_deleted`).
- **Historial**: lectura paginada por `(created_at, id)` descendente.
- **Listado**: `deleted=true` sin `contacts.delete` → 403. El cursor lleva `{tenant_id, sort, last_key, last_id}` firmado con HMAC-SHA256; un cursor de otra empresa, otro `sort` o manipulado → 422 `invalid_cursor`.
- **Rate limits** (`contacts.RateLimits()`): `contacts.create_per_user` 60/min, `contacts.note_per_user` 60/min. Mismas claves que el patrón de la 0004.
- **Logs de seguridad**: `securityLog` que solo acepta ids y acción (`block`, `delete`, `restore`, `erase`); sin nombres, emails, teléfonos, motivos ni ids externos.

## 7. Aislamiento (T10)

`tests/isolation/contacts.go` y alta en `Modules()`: operaciones de spec §11 (todas `Class: Tenant`, sin referencia a empresa), tablas con datos de B sembrados (un contacto, una identidad, una nota y un evento de B) y los ataques específicos: ficha de B pedida por A → 404; cursor de B → 422; `ResolveByIdentity` con `ctx` de A y conexión de B → error.

## 8. Frontend (T11–T14)

Módulo `web/apps/dashboard/src/modules/contacts` (ADR-0036/0038), sin ciclos con `identity` ni `tenancy`:
- `domain/`: `Contact`, `ContactSummary`, `ContactNote`, `ContactEvent`, `Identity`; `can(role, permission)` (misma matriz que el backend, solo para mostrar u ocultar acciones; viene de tenancy vía `RolePort` como en la 0004, no se importa tenancy); errores (`DuplicateContact`, `DuplicateDeletedContact`, `VersionConflict`, `ContactErased`, `Forbidden`).
- `ports/contacts-api-port.ts` y `adapters/http-contacts-api-adapter.ts` (funciones Orval; `code` → error de dominio).
- `application/use-cases/`: `list-contacts`, `get-contact`, `create-contact`, `update-contact`, `block-contact`, `unblock-contact`, `delete-contact`, `restore-contact`, `erase-contact`, `list-notes`, `add-note`, `edit-note`, `delete-note`, `list-history`.
- `presentation/`: `routes.ts` (`/contacts`, `/contacts/$contactId` bajo `tenantLayout`), páginas `ContactsPage` (tabla con carga infinita, buscador con `/`, orden, filtro de bloqueados, pestaña Eliminados), `ContactPage` (datos, identidades, notas, historial), diálogos (bloquear, borrar, anonimizar), view-models.
- Componentes de shadcn ya instalados en `packages/ui` (tabla, diálogo, tabs, formulario, esqueleto, toast). Si falta alguno, se añade con el MCP de shadcn en esa tarea.
- i18n: namespace `contacts` en `es` y `en`; la prueba de claves de la 0006 falla si falta una.
- Entrada "Contactos" en la navegación del shell.

## 9. Concurrencia y riesgos

| Riesgo | Cómo se resuelve |
|---|---|
| Dos webhooks crean el mismo contacto/identidad | Índice único parcial + `ON CONFLICT DO NOTHING` + releer; el perdedor deshace un **savepoint** (sin `DELETE`). Test de 20 en paralelo, ejecutado con el rol `omni_app` real. |
| Contacto huérfano sin identidad por un fallo a medias | Todo en una transacción; si falla, rollback entero. Un contacto sin identidades es válido igualmente (§5.13). |
| Bloqueo mutuo entre `erase` y `ResolveByIdentity` | Regla: contacto bloqueado **antes** de insertar o borrar sus hijos, y nunca `FOR SHARE` seguido de `UPDATE`. Si el resolve despierta con un contacto anonimizado, repite una vez y crea otro. Test con 50 repeticiones que comprueba que **nunca** devuelve un `contact.id` con `erased_at` y que no quedan identidades apuntando a anonimizados. |
| El bloqueo de fila del resolve serializa los mensajes de un mismo contacto | Aceptado y documentado (§6.1): el orden dentro de una conversación ya se serializa en la 0011 y los contactos distintos no se esperan. |
| Búsqueda lenta con miles de contactos | La búsqueda lee solo las filas de la empresa (índice de `tenant_id`): 5 ms con 10.000 (test T7b); mínimo 2 caracteres. Si crece a cientos de miles: ADR (función `SECURITY DEFINER` o `starts_with`, que es `leakproof`). |
| `ILIKE` con `%` o `_` del usuario | Se escapan antes de formar el patrón; parámetros siempre ligados, nunca texto concatenado. |
| Cursor manipulado o de otra empresa | HMAC con subclave derivada de `AUTH_SECRET` (como el código de `/setup`) y `tenant_id` dentro; 422 `invalid_cursor`. Rotar el secreto invalida los cursores abiertos (la UI vuelve a la primera página); con `APP_ENV=test` sin secreto cada réplica genera el suyo (ver `docs/guides/LOCAL_SETUP.md`). |
| Contactos sin nombre se saltan o se repiten al paginar | Orden con clave sin `NULL` y cursor con `name_is_null` (plan §5); test con nombres `NULL` repartidos en varias páginas. |
| Mensaje de error de PostgreSQL con email o teléfono llega a un log | El repositorio traduce `PgError` a errores de dominio y no lo envuelve (plan §6); el test de logs fuerza un duplicado y un `23503`. |
| `contact_events` es solo inserción | Semillas y limpieza de tests con el rol propietario (`testdb`), no con `omni_app`. |
| Fuga de datos personales a logs, métricas o el historial | `securityLog` solo ids; historial solo nombres de campo; test de logs; etiquetas de métricas sin valores libres. |
| Datos del proveedor sin normalizar (`external_id`) | Lo normaliza el adaptador del canal (0009/0018+); `contacts` lo guarda tal cual y lo compara exacto. Se documenta en la API Go. |
| La 0008 cambia la forma de la conexión | `ConnectionLookup` es un puerto de `contacts`: solo cambia su adaptador; la FK exige `(tenant_id, id)`, anotado en spec §8.4. |
| Restauración automática inesperada (un borrado vuelve a aparecer) | Es una decisión de la spec; queda marca `restored_by_message` visible en el historial; bloquear lo evita. |

## 10. Plan de tests

- **Unitarios:** normalización (tablas de casos), dominio del contacto (transiciones y eventos), cursor, permisos, `ResolveByIdentity` con repositorio falso.
- **Integración:** CRUD, duplicados, borrado/restauración/anonimización, notas, historial, búsqueda y orden, `EXPLAIN`, RLS y privilegios (`contact_events` solo inserción), FK compuestas, `ResolveByIdentity` (todas las ramas).
- **Concurrencia (`/concurrency-test`):** las 8 de spec §11 en `internal/modules/contacts/concurrency_integration_test.go`.
- **Aislamiento:** A/B por endpoint + registro de `tests/isolation`.
- **Frontend:** Vitest + MSW, y Playwright.
- `make check` en cada tarea; `make test-int` en las que tocan persistencia.

## 11. Revisión de arquitectura (subagente `architect`, 2026-12-11)

Veredicto: **OK con cambios**; no hace falta ninguna ADR nueva. Comprobado correcto: límites de módulo (solo paquetes raíz de `identity` y `tenancy`; `ConnectionLookup` como puerto), `UsersByIDsTx` existe, `AUTH_SECRET` sirve para firmar cursores, el `REVOKE` selectivo es viable, no hay red dentro de transacciones. Cambios incorporados:
- **Crítico**: sin `DELETE` de eventos (savepoint y evento `created` tras la identidad); contrato, declaraciones de aislamiento y handlers van en la misma tarea (`make check` los exige juntos); nunca `FOR SHARE` seguido de `UPDATE`, y el resolve repite si despierta con un anonimizado.
- **Alto**: savepoint en la edición ante `23505`; `tx` fuera de las firmas públicas; `If-Match`/`ETag`/428 sin precedente en el repo (helper en T1); migración de identidades separada de la 0008 (T3a/T3b); orden por nombre sin `NULL` en el keyset; relectura por las dos pistas y `ErrConflictUnresolved`.
- **Medio**: tareas T5, T7 y T13 partidas; claves i18n en cada tarea de frontend; errores de PostgreSQL sin PII; email solo ASCII; nombre de perfil y `external_id` acotados; FKs a `users`/`tenants` definidas; `EXPLAIN` con rol `omni_app`; `contact_deleted` definido.
- **Bajo**: `FOR NO KEY UPDATE`, nota sobre cursores y `AUTH_SECRET`, texto del árbol, tabla de errores de `unblock`, semillas con el rol propietario, skills citadas.

## 12. Análisis (`/analyze`, 2026-12-11)

Hecho en el hilo principal tras incorporar la revisión de §11. Cobertura: cada criterio de spec §12 tiene tarea y test (concurrencia → T6/T7a/T8; permisos → T2 y los handlers; anonimizar → T8; logs → T10; es/en → T12/T13; aislamiento → T7a–T10). Reglas de `CLAUDE.md`: `tenant_id` y `tx.WithTenant` ✅ (RLS en las cuatro tablas, el tenant sale del `ctx`); concurrencia en PostgreSQL ✅ (únicos parciales, `ON CONFLICT`, bloqueos de fila, `version`); idempotencia ✅ (`ResolveByIdentity`, acciones de estado); sin eventos, así que no aplica `InsertTx`; sin red en transacciones ✅; límites de módulo ✅ (`ConnectionLookup`); logs sin PII ✅ (T5b y T10); sin migraciones ya fusionadas editadas ✅.
- Corregido: el criterio "un agente no puede iniciar conversación con un bloqueado" no era comprobable en esta spec (no existen conversaciones); ahora se prueba `IsBlocked` y se delega la aplicación a 0011 y 0025.
- Abierto, sin bloquear: nombre exacto de la consulta pública de la 0008 (plan §2 punto 8).
- Listo para implementar: **sí**, empezando por T1, T2, T3a y T4; T3b y T6 esperan a la 0008.
