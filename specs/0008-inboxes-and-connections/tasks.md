# 0008 · Tareas

Spec: [spec.md](spec.md) · Plan: [plan.md](plan.md). Cada tarea: TDD, un commit, `make check` en verde; `make test-int` si toca persistencia. Regla de orden: una operación del contrato sin declarar en `tests/isolation` rompe `make check`, y una declarada sin montar rompe `make test-int`; por eso el contrato, las declaraciones y los handlers van juntos en T9.

## T1 · `platform/credcrypt` y configuración del cifrado  [estado: done]
- Módulo dueño: platform
- Depende de: —
- Archivos probables: `internal/platform/credcrypt/{credcrypt.go,credcrypt_test.go}`, `internal/platform/config/{config.go,encryption.go,encryption_test.go}`, `internal/bootstrap/` y `cmd/omni/` (fallo de arranque), `docker-compose.yml`, `docs/guides/LOCAL_SETUP.md`, fichero de ejemplo de entorno si existe, `docs/MULTITENANCY_SECURITY.md` §6
- Criterios de aceptación: `Keyring` con `Seal`/`Open` AES-256-GCM, formato versionado, nonce aleatorio, `key_id`, AAD de longitud fija (16 + 16 bytes + propósito) y byte de versión autenticado; AAD distinta, clave desconocida y manipulación fallan con `ErrDecrypt`/`ErrUnknownKey` y `Error()` nunca contiene el texto en claro; `SECRETS_ENCRYPTION_KEYS` obligatoria y válida en producción para `api|worker|all` (test de arranque real: el proceso no arranca con mensaje claro); clave fija de `development`/`test` rechazada en producción; variables documentadas.
- Tests a ejecutar: `go test ./internal/platform/credcrypt/... ./internal/platform/config/... ./internal/bootstrap/...`
- ¿Cambia contrato / migración / ADR?: aplica ADR-0040
- Paralelizable con: T2, T3, T4

## T2 · tenancy: permisos y API para otros módulos  [estado: done]
- Módulo dueño: tenancy
- Depende de: —
- Archivos probables: `internal/modules/tenancy/domain/role.go` (+test), `internal/modules/tenancy/tenancy.go`, `internal/modules/tenancy/app/` (`LockTenantTx`, `RolesByUsersTx`), `adapters/postgres/repo.go`
- Criterios de aceptación: `PermInboxesRead` (admin, supervisor, agent) y `PermInboxesManage` (admin) en la tabla de permisos y reexportados; `tenancy.LockTenantTx(ctx)` bloquea la fila de la empresa del `ctx` con `FOR UPDATE` (reutiliza `LockTenant` existente); `tenancy.RolesByUsersTx(ctx, ids) (map[uuid.UUID]Role, error)` solo de la empresa del `ctx`. Sin cambiar el comportamiento de la 0004.
- Tests a ejecutar: `go test ./internal/modules/tenancy/...`, `make test-int` (tenancy)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1, T3, T4

## T3 · Migración, consultas sqlc y `Seed` de aislamiento  [estado: done]
- Módulo dueño: integrations e inboxes (migración compartida)
- Depende de: —
- Archivos probables: `migrations/20261212120000_create_inboxes_and_connections.sql`, `db/queries/integrations/connections.sql`, `db/queries/inboxes/{inboxes,members}.sql`, `sqlc.yaml`, generados sqlc, `tests/isolation/{inboxes.go,registry.go,world.go}` (módulo con `Seed` por SQL directo y bytes ficticios en las columnas cifradas, campos `Company.ConnectionID`/`InboxID`, **sin operaciones**)
- Criterios de aceptación: esquema exacto de spec §8, incluido el `CHECK` de dos ramas (una desconectada con credenciales rellenas falla); RLS forzada en las tres tablas; índices únicos parciales; FKs compuestas y cascade de `inbox_members`; `Down` funciona; `TestSchema_TenantTablesHaveForcedRLS` y «toda tabla con `tenant_id` tiene `Seed`» en verde; test de integración que prueba (a) que quitar una membresía borra sus `inbox_members` con `omni_app` bajo `FORCE RLS` y (b) que dos empresas chocan en el índice de cuenta activa y que `INSERT … ON CONFLICT … DO NOTHING` lo detecta (verificaciones 1 y 2 del plan §2).
- Tests a ejecutar: `make gen`, `make check`, `make test-int`
- ¿Cambia contrato / migración / ADR?: migración sí
- Paralelizable con: T1, T2, T4

## T4 · integrations: dominio, tipos públicos, registro y proveedor de desarrollo  [estado: done]
- Módulo dueño: integrations
- Depende de: —
- Archivos probables: `internal/modules/integrations/{integrations.go,module.go}`, `domain/{connection.go,token.go,errors.go}` (+tests), `app/ports.go`, `internal/modules/integrations/devprovider/`, `.golangci.yml` (bloques depguard), `internal/bootstrap/bootstrap.go` (solo cablear el registro)
- Criterios de aceptación: `Connection`, estados `active`/`disconnected` y sus transiciones; **tipos públicos fijados para que T7 no espere a T5/T6**: `Provider`, `Field`, `Account`, `Prepared`, `ErrNotFound`, `ErrRejected`, `ErrUnavailable`, `ErrExternalIDMismatch`, `ErrAccountInUse{ConnectionID}` y la interfaz del servicio; token de webhook (`tenant_id ‖ 32 bytes`, hash SHA-256; un token mal formado o de longitud/base64 inválidos → `ErrNotFound` sin abrir transacción); `RegisterProvider` (clave duplicada y registro después de arrancar → error); `devprovider` (`dev_fake`) con `token == "invalid"` → `ErrRejected` y `"down"` → `ErrUnavailable`, registrado solo si `Env != Production`; depguard prohíbe importar `domain/app/adapters` de `integrations` desde otros módulos (se comprueba a mano que un import prohibido falla y que `bootstrap` puede importar `devprovider`).
- Tests a ejecutar: `go test ./internal/modules/integrations/...`, `golangci-lint run ./...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1, T2, T3

## T5 · integrations: preparar, verificar, conectar y leer  [estado: todo]
- Módulo dueño: integrations
- Depende de: T1, T3, T4
- Archivos probables: `internal/modules/integrations/app/{prepare.go,connect.go,get.go,service.go,security_log.go,metrics.go}`, `adapters/postgres/repo.go` (+`sqlcgen`), `integrations.go`
- Criterios de aceptación: `Prepare` normaliza y hace la comprobación previa **solo de la misma empresa** con una lectura corta propia; `Verify` recibe un `ctx` sin transacción (el fake lo comprueba); `ConnectTx` cifra credenciales y token con AAD de longitud fija y guarda el hash; cero filas del `INSERT … DO NOTHING` → `ErrAccountInUse` con `ConnectionID` solo si es de la misma empresa; `Get` sin credenciales ni configuración; ningún secreto en logs, métricas, trazas ni errores (test que captura `slog` durante conectar y un `Verify` fallido); errores de validación sin valores de campos secretos; clave desconocida → error claro sin datos.
- Tests a ejecutar: unitarios con fakes; `make test-int` (repositorio: credenciales no aparecen en claro en ninguna columna; copiar el blob a otra fila no se descifra)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T7

## T6 · integrations: desconectar, reconectar, detalle y webhook  [estado: todo]
- Módulo dueño: integrations
- Depende de: T5
- Archivos probables: `internal/modules/integrations/app/{disconnect.go,reconnect.go,details.go,resolve.go}` (+tests), `adapters/postgres/repo.go`, `integrations.go`
- Criterios de aceptación: `DisconnectTx` idempotente y anula credenciales; `ReconnectTx` exige el mismo `external_id` (`ErrExternalIDMismatch`), genera token nuevo, ejecuta el `UPDATE` dentro de un `SAVEPOINT` y devuelve `ErrAccountInUse{ConnectionID}` consultando tras el rollback al savepoint; `Details` (config, `credentials_set`, URL) y, con clave desconocida, URL vacía y log de error sin datos (no error); `ResolveWebhook` abre `tx.WithTenant` con la empresa del token y devuelve `ErrNotFound` para token inexistente, de otra empresa o conexión desconectada.
- Tests a ejecutar: unitarios con fakes; `make test-int`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T7

## T7 · inboxes: dominio, repositorio, lectura, ajustes y miembros  [estado: todo]
- Módulo dueño: inboxes
- Depende de: T2, T3, T4
- Archivos probables: `internal/modules/inboxes/{inboxes.go,module.go}`, `domain/{inbox.go,settings.go,errors.go}` (+tests), `app/{ports.go,service.go,list.go,update.go,members.go}`, `adapters/postgres/repo.go` (+`sqlcgen`), `.golangci.yml`
- Criterios de aceptación: validación de nombre y ajustes (spec §5); `List` por rol (admin todas, otros solo las suyas; `include_archived` solo admin) con resumen de conexión **sin** `webhook_url` ni campos de admin para no-admin; `Get` ajeno → `ErrNotFound`; `Update` con `version` y `archived_at IS NULL`; `AddMembers` con `GetInboxForShare`, bandeja archivada rechazada, idempotente, máximo 100 ids, violación de FK → `ErrInvalidMember` sin añadir ninguno; `RemoveMember` idempotente; `ListMembers` con nombre/email (identity) y rol (tenancy); API pública `Get`, `ByConnection`, `IsMember`, `MemberUserIDs`, `Policy`. Usa un fake del servicio de `integrations` (tipos de T4).
- Tests a ejecutar: unitarios con fakes; `make test-int` (inboxes: visibilidad por rol, cascade al quitar la membresía)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T5, T6

## T8 · inboxes: crear, desconectar, reconectar y archivar  [estado: todo]
- Módulo dueño: inboxes
- Depende de: T6, T7
- Archivos probables: `internal/modules/inboxes/app/{create.go,disconnect.go,reconnect.go,archive.go}` (+tests), `security_log.go`, `metrics.go`
- Criterios de aceptación: orden `Prepare` → `Verify` (sin tx) → `tx.WithTenant { LockTenantTx, contar ≤ 100, ConnectTx, InsertInbox, AddMembers }` con el bloqueo de empresa tomado después de `Verify`; orden de bloqueos empresa → bandeja → conexión; credenciales rechazadas → `credentials_rejected` y proveedor caído → `provider_unavailable` sin escribir nada; el `ConnectionID` de `ErrAccountInUse` se traduce a `inbox_id` con `ByConnection` (`already_connected`) y, si no hay, `external_id_in_use`; nombre repetido deshace también la conexión; `Reconnect` empieza con `GetInboxForUpdate` y comprueba archivada y estado bajo ese bloqueo, mismo id externo; `Archive` bloquea la bandeja, desconecta y archiva en una transacción; `Disconnect` lee antes la bandeja (404) y es idempotente; logs y métricas de spec §10 sin datos de la cuenta.
- Tests a ejecutar: unitarios con fakes (incluida la comprobación «sin tx durante Verify» y el orden de bloqueos); `make test-int`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## T9 · Contrato, declaraciones de aislamiento, HTTP y bootstrap  [estado: todo]
- Módulo dueño: inboxes
- Depende de: T8
- Archivos probables: `contracts/openapi/paths/inboxes.yaml`, `contracts/openapi/schemas/inboxes.yaml`, `contracts/openapi/openapi.yaml`, `contracts/openapi/responses/errors.yaml`, `internal/modules/inboxes/adapters/http/{cfg.yaml,generate.go,handler.go,errors.go}`, `inboxes.go` (`RateLimits`, `Handler`), `internal/bootstrap/{bootstrap.go,router_test.go}`, `internal/platform/httpx/` (plantilla de ruta en log de acceso/trazas/métricas), `tests/isolation/{inboxes.go,registry.go}` (las 11 operaciones, `Class: Tenant`, con `Body`/`PathIDs`), `tests/testkit/env.go` (proveedores extra)
- Criterios de aceptación: los 11 endpoints, esquemas y `code` de spec §7 (`Connection` con campos solo-admin; `webhook_url` solo en detalle, creación y reconexión); 403 `TenantForbidden`; ninguna ruta en `publicAuthRoutes`; `make gen` genera Go (strict) y Orval (+MSW) sin editar generados; `ToHTTP` traduce todos los errores de dominio (404 sin diferenciar acceso/inexistente; cuerpo fijo de `external_id_in_use`); política `inboxes.connect` (10/h por empresa) sumada en `bootstrap`; `GET /providers` solo admin; `devprovider` registrado fuera de producción; el log de acceso, las trazas y las métricas usan la plantilla `/webhooks/{provider}/{token}` y nunca el token (test); tests de handler con sesión y empresa reales: 401/403/404/409/422/429/503 y ninguna respuesta contiene credenciales ni token en claro fuera de `webhook_url`. Si el diff pasa de ~400 líneas sin generados, partir en dos commits en este orden: (1) contrato + declaraciones + lecturas/ajustes/miembros + bootstrap, con las operaciones de ciclo de vida respondiendo ya con su implementación; (2) tests de handler y rate limit.
- Tests a ejecutar: `make gen`, `make check`, `make test-int`
- ¿Cambia contrato / migración / ADR?: contrato sí
- Paralelizable con: —

## T10 · Aislamiento adversarial y documentación de seguridad  [estado: todo]
- Módulo dueño: platform (tests transversales) + inboxes/integrations
- Depende de: T9
- Archivos probables: `tests/isolation/{inboxes.go,integrations.go}`, `tests/isolation/*_integration_test.go` (casos adversarios), `docs/MULTITENANCY_SECURITY.md` §6, §7 y §9, `docs/DOMAIN_MODEL.md`
- Criterios de aceptación: `Seed` por los casos de uso reales (en vez de SQL); `IDs()` incluye `ConnectionID`/`InboxID`; casos de spec §11 (404 por UUID, `invalid_member` con persona de B, FK compuesta entre empresas a nivel de BD, `ResolveWebhook` con id de empresa cambiado, igualdad de las respuestas `external_id_in_use`, AAD con credenciales copiadas, credenciales de A no descifrables en una fila de B); `MULTITENANCY_SECURITY.md` documenta la excepción del id de empresa dentro del token de webhook (§7) y el cifrado concreto (§6) y la tabla de §9; sin ninguna operación, tabla o job sin declarar.
- Tests a ejecutar: `make check`, `make test-int`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T11, T12

## T11 · Tests de concurrencia  [estado: todo]
- Módulo dueño: inboxes
- Depende de: T9
- Archivos probables: `internal/modules/inboxes/concurrency_integration_test.go`
- Criterios de aceptación: con `/concurrency-test`: 2 empresas × 50 conectando la misma cuenta → una activa, el resto 409; doble envío de la misma empresa; 150 creaciones con tope 100; desconectar vs reconectar; reconectar contra otra empresa que toma la cuenta; **reconectar vs archivar** (nunca una archivada con la cuenta activa); añadir miembro vs quitar de la empresa; añadir miembro vs archivar; dos `PATCH` con la misma `version`; archivar vs crear con el mismo nombre. Cada test comprueba el invariante en la base de datos, no solo las respuestas.
- Tests a ejecutar: `make test-int`, `make test-race`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T10, T12

## T12 · Frontend: módulo `inboxes` (dominio, puertos, adaptador, casos de uso)  [estado: todo]
- Módulo dueño: web/inboxes
- Depende de: T9 (cliente Orval y MSW generados)
- Archivos probables: `web/apps/dashboard/src/modules/inboxes/{domain,ports,adapters,application}/`, `web/apps/dashboard/src/shared/di/`, tests del adaptador con MSW generado
- Criterios de aceptación: arquitectura de ADR-0036 (el test de arquitectura pasa); casos de uso para listar, crear, ajustar, miembros, desconectar, reconectar y archivar; errores del servidor mapeados a errores de dominio; las credenciales no se cachean (ni en TanStack Query ni en el estado).
- Tests a ejecutar: `pnpm -C web test`, `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T10, T11

## T13 · Frontend: lista y detalle de bandejas e i18n  [estado: todo]
- Módulo dueño: web/inboxes
- Depende de: T12
- Archivos probables: `web/apps/dashboard/src/modules/inboxes/presentation/{pages,components,hooks,view-models}`, `routes.ts`, `web/apps/dashboard/src/app/` (ruta y entrada de menú), `web/apps/dashboard/src/shared/i18n/{es,en}/inboxes.json`
- Criterios de aceptación: lista (vacía, cargando, error, sin canales disponibles), detalle con pestañas General/Miembros/Conexión, avisos de 409 y 503, confirmaciones de desconectar/archivar, copiar URL del webhook, reconectar; vistas de supervisor y agente en solo lectura; shadcn/ui; teclado y foco; textos solo por i18n en es y en con test que falla si falta una clave; axe sin violaciones.
- Tests a ejecutar: `pnpm -C web test`, `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T10, T11

## T14 · Frontend: asistente de creación de bandeja  [estado: todo]
- Módulo dueño: web/inboxes
- Depende de: T13
- Archivos probables: `web/apps/dashboard/src/modules/inboxes/presentation/components/create-inbox-*`, `shared/i18n/{es,en}/inboxes.json`
- Criterios de aceptación: 4 pasos (canal desde `/providers`; campos generados desde `fields`, los `secret` como contraseña y sin mostrarse al volver atrás; nombre y ajustes con la explicación de la ventana «0 = una conversación nueva cada vez»; miembros); errores de credenciales rechazadas junto al formulario, proveedor caído con «Reintentar» sin perder lo escrito, cuenta en uso (con enlace a la bandeja si es de la misma empresa); claves `providers.<provider>.fields.*` (incluida `dev_fake`) cubiertas por el test de i18n.
- Tests a ejecutar: `pnpm -C web test`, `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## T15 · E2E y cierre  [estado: todo]
- Módulo dueño: web/inboxes
- Depende de: T10, T11, T14
- Archivos probables: `web/apps/dashboard/e2e/inboxes.spec.ts`, `specs/0008-inboxes-and-connections/spec.md` (estado `Implemented`), `docs/specs` índice si existe
- Criterios de aceptación: con `APP_ENV=development` y `dev_fake`: crear una bandeja, añadir un miembro y verla como ese agente; cambiar ajustes; credenciales rechazadas; desconectar y reconectar; archivar; cambiar de idioma; sin secretos visibles tras guardar. Cada criterio de spec §12 mapeado a su test; estado de la spec `Implemented`.
- Tests a ejecutar: `make e2e`, `make check`, `make test-int`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## Orden y paralelismo
- **Frontera inicial** (cuatro en paralelo): T1, T2, T3, T4.
- Después: T5 (tras T1, T3, T4) → T6 (tras T5). T7 (tras T2, T3, T4) en paralelo con T5 y T6, usando un fake de los tipos de T4. T8 tras T6 y T7. T9 tras T8.
- Después de T9: T10, T11 y T12 en paralelo. T13 tras T12; T14 tras T13; T15 al final.
- **Archivos que tocan varias tareas (ir en serie):** `.golangci.yml` (T4, T7), `internal/modules/integrations/integrations.go` (T4, T5, T6), `internal/modules/inboxes/inboxes.go` (T7, T9), `internal/bootstrap/bootstrap.go` (T1, T4, T9), `tests/isolation/{inboxes,registry,world}.go` (T3 siembra por SQL, T9 declara operaciones, T10 siembra por casos de uso y añade ataques), `tests/testkit/env.go` (T9), `shared/i18n/*/inboxes.json` (T13, T14), `sqlc.yaml` (solo T3), `docs/MULTITENANCY_SECURITY.md` (T1, T10).
