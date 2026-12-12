# 0007 · Tareas

Spec: [spec.md](spec.md) · Plan: [plan.md](plan.md). Cada tarea: TDD, un commit, `make check` en verde; `make test-int` si toca persistencia. **Regla del contrato:** `make check` exige que cada operación del contrato esté declarada en `tests/isolation/contacts.go`, así que cada tarea que añade rutas al contrato añade también sus handlers y sus declaraciones (con su `Seed`). **Requisito previo solo de T3b, T6 y la parte de identidades de la ficha: la spec 0008 implementada y fusionada** (`channel_connections` con `UNIQUE (tenant_id, id)` y una consulta pública de `provider` y etiqueta).

## T1 · Cabeceras `If-Match`/`ETag` en la plataforma  [estado: done]
- Módulo dueño: platform
- Depende de: —
- Archivos probables: `internal/platform/httpx/{etag.go,etag_test.go}`, `contracts/openapi/components/` (parámetro `If-Match`, respuestas 409 con `code` y 428), `internal/platform/httpx/headers.go` (`no-store` en `/api/v1/contacts*`)
- Criterios de aceptación: helper que lee `If-Match: "<n>"` (ausente → 428 `precondition_required`; mal formado → 422) y escribe `ETag: "<n>"`; el parámetro y las respuestas comunes en el contrato; se comprueba que `oapi-codegen` strict permite leer la cabecera y devolver `ETag`; no hay precedente en el repo (el plan lo documenta); `no-store` para `/contacts*`.
- Tests a ejecutar: `go test ./internal/platform/httpx/...`, `make check`
- ¿Cambia contrato / migración / ADR?: componentes de contrato sí (sin rutas)
- Paralelizable con: T2, T3a, T4

## T2 · tenancy: permisos de contactos  [estado: done]
- Módulo dueño: tenancy
- Depende de: —
- Archivos probables: `internal/modules/tenancy/domain/role.go` y su test, `internal/modules/tenancy/tenancy.go` (constantes exportadas), `web/apps/dashboard/src/modules/tenancy/domain/role.ts` y su test
- Criterios de aceptación: `contacts.read`, `contacts.write`, `contacts.block`, `contacts.delete`, `contacts.erase` con la matriz de spec §3 en backend y frontend; exportados como `tenancy.PermContacts…`; el test de la matriz recorre todos los permisos × roles.
- Tests a ejecutar: `go test ./internal/modules/tenancy/...`, `pnpm --filter dashboard test -- role`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1, T3a, T4

## T3a · Migración de contactos, notas y eventos  [estado: done]
- Módulo dueño: contacts
- Depende de: —
- Archivos probables: `migrations/<ts>_create_contacts_tables.sql`, `db/queries/contacts/{contacts,notes,events}.sql`, `sqlc.yaml`, generados sqlc. Usar la skill `/db-migration`.
- Criterios de aceptación: `contacts`, `contact_notes`, `contact_events` con el esquema de spec §8.1 y plan §5 (CHECKs, únicos parciales, FK a `tenants` y a `users`, índices de listado sin `NULL`; sin trigram, ver plan §5); RLS forzada; `REVOKE UPDATE, DELETE` de `contact_events` a `omni_app`; `Down` funciona; consultas de plan §5 (`FOR NO KEY UPDATE`/`FOR SHARE`, `ON CONFLICT`, keyset en dos ramas).
- Tests a ejecutar: `make gen`, `make test-int` (esquema `TestSchema_TenantTablesHaveForcedRLS`, migración arriba/abajo, constraints: email repetido, teléfono mal formado, `erased` con datos → error, `contact_events` sin UPDATE/DELETE para `omni_app`; semillas con el rol propietario)
- ¿Cambia contrato / migración / ADR?: migración sí
- Paralelizable con: T1, T2, T4

## T3b · Migración de identidades de contacto  [estado: done]
- Módulo dueño: contacts
- Depende de: T3a, **spec 0008 fusionada**
- Archivos probables: `migrations/<ts>_create_contact_identities.sql` (timestamp posterior a la migración de `channel_connections`), `db/queries/contacts/identities.sql`, generados sqlc
- Criterios de aceptación: `contact_identities` con `UNIQUE (tenant_id, connection_id, external_id)`, `CHECK` de longitud de `external_id`, FK compuestas a `contacts` y a `channel_connections (ON DELETE RESTRICT)`, RLS forzada; consultas `FindIdentity`, `InsertIdentity … ON CONFLICT DO NOTHING RETURNING`, `DeleteIdentitiesByContact`, `ListIdentitiesByContact`.
- Tests a ejecutar: `make gen`, `make test-int` (esquema, migración arriba/abajo, identidad con conexión de otra empresa → error FK, duplicado → `ON CONFLICT`)
- ¿Cambia contrato / migración / ADR?: migración sí
- Paralelizable con: T5b, T7a

## T4 · contacts: dominio  [estado: done]
- Módulo dueño: contacts
- Depende de: —
- Archivos probables: `internal/modules/contacts/domain/{email.go,phone.go,contact.go,note.go,cursor.go,errors.go}` y tests
- Criterios de aceptación: normalización de email (minúsculas, recorte, solo ASCII, `net/mail`, 254) y de teléfono (E.164 por regex, separadores) con tabla de casos incluidos `É`/`İ` y entradas raras; nombre de perfil acotado (recorte, 200 runas, caracteres de control) y `external_id` 1–255; transiciones puras de bloquear/desbloquear/borrar/restaurar/anonimizar (idempotencia, anonimizado no se bloquea ni restaura) que devuelven el evento de historial con solo nombres de campo; regla de nota (1–5.000, autor/admin); cursor firmado (HMAC con tenant y `sort`, `name_is_null`; manipulado u otra empresa → error).
- Tests a ejecutar: `go test ./internal/modules/contacts/domain/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1, T2, T3a

## T5a · contacts: esqueleto del módulo y registro de aislamiento  [estado: done]
- Módulo dueño: contacts
- Depende de: T2, T4
- Archivos probables: `internal/modules/contacts/{contacts.go,module.go}`, `app/{ports.go,security_log.go,metrics.go}`, `internal/bootstrap/bootstrap.go`, `.golangci.yml` (depguard), `tests/isolation/contacts.go` (esqueleto sin operaciones) y alta en `Modules()`. Usar la skill `/new-module`.
- Criterios de aceptación: estructura de plan §6; bloques depguard `contacts-internals` y `contacts-app-no-adapters` (un import prohibido hace fallar el lint); puerto `ConnectionLookup` con fake (se cablea a la 0008 en T6); `RateLimits()`; `make check` verde (todavía no hay rutas en el contrato).
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T3a, T11 (no: T11 espera al contrato completo)

## T5b · contacts: repositorio  [estado: done]
- Módulo dueño: contacts
- Depende de: T3a, T5a
- Archivos probables: `internal/modules/contacts/adapters/postgres/{repo.go,repo_integration_test.go}`
- Criterios de aceptación: implementa los puertos con las consultas de T3a; traduce `*pgconn.PgError` a errores de dominio (`23505` → duplicado, `23503` → `ErrConnectionNotInTenant`) **sin envolver el original**; `Savepoint` disponible para los casos de uso; todo dentro de la transacción del `ctx` (sin ella → `tx.ErrNoTx`).
- Tests a ejecutar: `make test-int` (repositorio con el rol `omni_app`)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T3b, T7a

## T6 · contacts: `ResolveByIdentity`, `IsBlocked` y `Get`  [estado: done]
- Módulo dueño: contacts
- Depende de: T3b, T5b, 0008 (`ConnectionLookup` real)
- Archivos probables: `internal/modules/contacts/app/resolve.go`, `contacts.go` (API pública `ResolveByIdentity(ctx, in)`), `internal/bootstrap/bootstrap.go` (adaptador de `ConnectionLookup`), tests unitarios con fakes, `concurrency_integration_test.go`
- Criterios de aceptación: algoritmo de plan §6.1 (identidad encontrada, por pista de teléfono y de email, dos pistas a contactos distintos, nueva, restaurada por mensaje, bloqueada sin restaurar, nombre de perfil solo si no hay nombre, pista inválida ignorada, `ErrInvalidExternalID`, savepoint perdido sin `DELETE`, `ErrConflictUnresolved`, repetición una vez si despierta con un anonimizado); evento `created` tras la identidad; nunca `FOR SHARE` seguido de `UPDATE`; sin red; métricas; sin PII en logs; el tenant sale del `ctx`.
- Tests a ejecutar: `go test ./internal/modules/contacts/...`, `make test-int` **con el rol `omni_app`**, `/concurrency-test`: 20 `ResolveByIdentity` con la misma identidad nueva → 1 contacto y 1 identidad; 20 con la misma identidad sobre un contacto borrado y otros 20 sobre uno sin nombre (sin deadlock); 20 con la misma identidad y `MatchPhone` de un contacto manual → el manual; mismo teléfono por dos conexiones → 1 contacto y 2 identidades; pista de teléfono de un contacto y de email de otro; `erase` en paralelo (50 repeticiones) → nunca se devuelve un `contact.id` con `erased_at` y no quedan identidades apuntando a anonimizados; bloquear en paralelo con mensajes entrantes
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T7a, T7b

## T7a · contacts: crear, ver y editar  [estado: done]
- Módulo dueño: contacts
- Depende de: T1, T5b
- Archivos probables: `contracts/openapi/paths/contacts.yaml` y `schemas/contacts.yaml` (rutas `POST /contacts`, `GET /contacts/{id}`, `PATCH /contacts/{id}`), `app/{create,get,update}.go`, `adapters/http/{cfg.yaml,generate.go,handler.go,handler_contacts.go}`, `tests/isolation/contacts.go` (operaciones y `Seed`), tests
- Criterios de aceptación: spec §7; duplicados → 409 `duplicate_contact`/`duplicate_deleted_contact` (incluida la carrera `23505` con savepoint); `If-Match`/`ETag`/428/409; si no cambia nada no sube `version`; rate limit; un borrado es 404 sin `contacts.delete`; la ficha incluye `identities` (vacías hasta T3b; con `provider` y etiqueta después) y `blocked_by` con nombre vía `identity.UsersByIDsTx`; `make check` verde con las operaciones declaradas.
- Tests a ejecutar: `make check`, `make test-int` (CRUD, duplicados); concurrencia: 10 creaciones del mismo email → 1 creada y 9 × 409; 2 `PATCH` con la misma versión → 1 × 200 y 1 × 409; 2 `PATCH` distintos al mismo email nuevo → 1 ganador y 1 × 409
- ¿Cambia contrato / migración / ADR?: contrato sí
- Paralelizable con: T6, T7b (archivos distintos)

## T7b · contacts: listar y buscar  [estado: done]
- Módulo dueño: contacts
- Depende de: T7a
- Archivos probables: `contracts/openapi/paths/contacts.yaml` (`GET /contacts`), `app/list.go`, `adapters/http/handler_list.go`, `tests/isolation/contacts.go`, tests
- Criterios de aceptación: cursor firmado con `sort` (`name` sin `NULL` en la clave y `recent`), `q` (escapado, mín. 2, teléfono por dígitos), `blocked`, `deleted` (403 sin `contacts.delete`), `limit`; cursor manipulado u otra empresa → 422 `invalid_cursor`.
- Tests a ejecutar: `make check`, `make test-int` (búsqueda con y sin separadores, orden, nombres `NULL` repartidos en varias páginas, `EXPLAIN` con 10.000 filas **con el rol `omni_app` y dentro de `WithTenant`**; si no usa el índice, aplicar la alternativa del plan §5)
- ¿Cambia contrato / migración / ADR?: contrato sí
- Paralelizable con: T6, T8

## T8 · contacts: bloquear, borrar, restaurar y eliminar datos personales  [estado: done]
- Módulo dueño: contacts
- Depende de: T7a
- Archivos probables: `contracts/openapi/paths/contacts.yaml` (`block`, `unblock`, `DELETE`, `restore`, `erase`), `app/{block,delete,restore,erase}.go`, `adapters/http/handler_state.go`, `tests/isolation/contacts.go`, tests
- Criterios de aceptación: spec §5.7–5.9 y plan §6.2: idempotencia con un solo evento; motivo ≤ 500; anonimizar vacía datos, borra notas e identidades, limpia el bloqueo, conserva `id` e historial y es irreversible (restaurar → 409 `contact_erased`; bloquear → 422); un borrado: 404 sin `contacts.delete`, 409 `contact_deleted` con él al bloquear; permisos por rol; logs de seguridad sin datos personales.
- Tests a ejecutar: `make check`, `make test-int`; concurrencia: 10 `DELETE` simultáneos → un solo evento `deleted`; 10 `block` simultáneos → un solo evento
- ¿Cambia contrato / migración / ADR?: contrato sí
- Paralelizable con: T7b, T9 (un archivo de handler por tema)

## T9 · contacts: notas e historial  [estado: done]
- Módulo dueño: contacts
- Depende de: T7a
- Archivos probables: `contracts/openapi/paths/contacts.yaml` (notas e historial), `app/{notes,history}.go`, `adapters/http/handler_notes.go`, `tests/isolation/contacts.go`, tests
- Criterios de aceptación: spec §5.10–5.11: crear, listar, editar (solo autor, `edited_at`), borrar (autor o `contacts.delete`); sin notas nuevas en borrados o anonimizados (409 `contact_deleted`); autor con nombre; historial paginado de solo lectura con `fields` solo en `updated`. Con T9 el contrato queda completo.
- Tests a ejecutar: `make check`, `make test-int`
- ¿Cambia contrato / migración / ADR?: contrato sí
- Paralelizable con: T7b, T8

## T10 · Aislamiento de tenant, logs y datos de desarrollo  [estado: done]
- Nota: no existe mecanismo de semilla de desarrollo en el repo; no se añade uno aquí (queda como pendiente para una tarea de seed general).
- Módulo dueño: contacts (+ tests/isolation)
- Depende de: T6, T7b, T8, T9
- Archivos probables: `tests/isolation/contacts.go` (ataques específicos), `internal/modules/contacts/isolation_integration_test.go`, `internal/modules/contacts/logs_integration_test.go`, semilla de desarrollo (contactos de ejemplo en la empresa demo)
- Criterios de aceptación: spec §11 (aislamiento): las 14 operaciones y 4 tablas declaradas y con datos de B, ataques de plan §7 (ficha de B → 404, cursor de B → 422, `ResolveByIdentity` con conexión de B → `ErrConnectionNotInTenant`); test de logs que fuerza un duplicado y un `23503` y comprueba que no aparecen email, teléfono, nombre, notas ni `external_id`.
- Tests a ejecutar: `make check`, `make test-int` (aislamiento y logs)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T11–T14

## T11 · Frontend: dominio, puertos, adaptador y casos de uso  [estado: done]
- Módulo dueño: web/contacts
- Depende de: T9 (contrato completo generado), T2
- Archivos probables: `web/apps/dashboard/src/modules/contacts/{domain,ports,adapters,application/use-cases}/**`, `shared/di`, `src/test/architecture.test.ts` (si hay lista de módulos)
- Criterios de aceptación: plan §8; errores de dominio por `code`; `RolePort` sin importar tenancy; casos de uso con puertos falsos; límites de módulos respetados por el test de arquitectura.
- Tests a ejecutar: `pnpm --filter dashboard test`, `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T5b–T10 (solo contra el contrato ya generado y los mocks MSW)

## T12 · Frontend: página Contactos (lista y búsqueda)  [estado: done]
- Módulo dueño: web/contacts
- Depende de: T11
- Archivos probables: `presentation/{routes.ts,pages/ContactsPage.tsx,components/ContactsTable.tsx,...}`, `app/routes/index.ts`, entrada "Contactos" en la navegación del shell, `shared/i18n/locales/{es,en}/contacts.json` (claves de esta pantalla)
- Criterios de aceptación: spec §9: tabla con carga infinita, buscador (`/` lo enfoca), orden, filtro de bloqueados, pestaña Eliminados solo para admin con Restaurar; estados cargando, vacío, sin resultados, error con reintento; acciones ocultas según rol; **sus claves es/en incluidas** (el test de la 0006 las exige).
- Tests a ejecutar: Vitest + MSW de la página y sus estados, `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T13a

## T13a · Frontend: ficha, datos, identidades e historial  [estado: done]
- Módulo dueño: web/contacts
- Depende de: T11
- Archivos probables: `presentation/{pages/ContactPage.tsx,components/{ContactForm,IdentitiesCard,HistoryCard}.tsx}`, claves es/en de esta pantalla
- Criterios de aceptación: spec §9: edición con `If-Match` y aviso de conflicto con "ver cambios"; 409 de duplicado con enlace al existente; identidades (canal, etiqueta, id externo); historial; claves es/en incluidas.
- Tests a ejecutar: Vitest + MSW, `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T12

## T13b · Frontend: notas y diálogos de acciones  [estado: done]
- Módulo dueño: web/contacts
- Depende de: T13a
- Archivos probables: `presentation/components/{NotesCard,BlockDialog,DeleteDialog,EraseDialog}.tsx`, claves es/en
- Criterios de aceptación: notas (`Ctrl/Cmd+Enter`, editar y borrar según permiso); bloquear con motivo opcional; borrar con confirmación que dice que se puede restaurar; anonimizar escribiendo el nombre (o "ELIMINAR"/"DELETE" si no tiene) con aviso de irreversible; claves es/en incluidas.
- Tests a ejecutar: Vitest + MSW (cada acción y error), `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## T14 · E2E y documentación  [estado: done]
- Nota: el E2E (`e2e/contacts.spec.ts`) está escrito y comprueba tipos, pero no se ejecutó en local: necesita backend + base de datos de desarrollo y no se aplicaron migraciones sin fusionar a la BD compartida. Lo ejecuta el CI.
- Módulo dueño: web/contacts (+ docs)
- Depende de: T10, T12, T13b
- Archivos probables: `web/apps/dashboard/e2e/contacts.spec.ts`, `docs/DOMAIN_MODEL.md` (entidad `Contact` con borrado lógico y bloqueo)
- Criterios de aceptación: E2E de spec §11 (crear, editar, nota, bloquear, borrar, ver en Eliminados, restaurar; el agente no ve bloquear ni borrar); documentación al día.
- Tests a ejecutar: `make check`, `make test-int`, Playwright del flujo
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## T15 · Cierre de la spec  [estado: todo]
- Módulo dueño: —
- Depende de: T14
- Archivos probables: `specs/0007-contacts/spec.md` (Estado: Implemented con fecha), `specs/0007-contacts/tasks.md`
- Criterios de aceptación: criterios de aceptación de spec §12 marcados; informe final con las obligaciones de §8.5 recordadas a las specs 0010, 0011, 0012 y 0025.
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## Orden y paralelismo
- Frontera inicial: **T1, T2, T3a, T4** (en paralelo). T3b y T6 esperan a la 0008.
- Backend: T5a → T5b → T7a → {T6 (tras T3b), T7b, T8, T9} → T10.
- Frontend: T11 cuando el contrato está completo (T9); T12 y T13a en paralelo; T13b; T14; T15.
- **Archivos que tocan varias tareas (ir en serie):** `contracts/openapi/paths/contacts.yaml` y `schemas/contacts.yaml` (T7a, T7b, T8, T9: cada una añade sus rutas; si van en paralelo, fusionar con cuidado), `tests/isolation/contacts.go` (T5a, T7a, T7b, T8, T9, T10), `internal/bootstrap/bootstrap.go` (T5a y T6), `.golangci.yml` y `sqlc.yaml` (solo T5a y T3a), `app/routes/index.ts` y la navegación del shell (T12), `docs/DOMAIN_MODEL.md` (T14), `shared/i18n/locales/*/contacts.json` (T12, T13a, T13b).
