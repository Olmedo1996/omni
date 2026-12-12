# 0008 · Plan técnico

Spec: [spec.md](spec.md) · ADRs: 0003, 0004, 0006, 0007, 0017, 0018, 0020, 0023, 0026, 0029, 0030, 0036, 0037, 0038, **0040** · Fecha: 2026-12-11

## 1. Enfoque

De abajo arriba y con la base de datos como árbitro: primero lo transversal (cifrado `platform/credcrypt` y su configuración, permisos de `tenancy` y la migración); después el módulo `integrations` (hoja del grafo: no conoce las bandejas), luego `inboxes` (que lo usa) y después el HTTP **con el contrato, las declaraciones de aislamiento y los handlers en la misma tarea** (una operación del contrato sin declarar rompe `make check`, y una declarada sin montar rompe `make test-int`), y al final aislamiento adversarial, concurrencia y frontend (contra los mocks MSW generados). Lo que la spec no pide queda fuera.

Conceptos nuevos (para Diego):
- **Puerto y registro (`Provider`).** Un *puerto* es una interfaz Go que define el núcleo y que implementan los adaptadores. Aquí `integrations` define `Provider` y un registro (un `map` protegido por mutex que se llena **una vez al arrancar**, en `internal/bootstrap`, y después solo se lee). En Go una interfaz se cumple sola: un tipo que tiene los métodos ya es un `Provider`, sin escribir «implements». Es el único mutex del módulo y no protege datos de negocio (la regla de «nada de mutex para corrección» habla de invariantes que decide PostgreSQL).
- **`ON CONFLICT … DO NOTHING RETURNING`.** Un `INSERT` que, si choca con un índice único, **no falla**: devuelve cero filas. En PostgreSQL un error dentro de una transacción la deja inservible (hay que hacer rollback); con `DO NOTHING` seguimos en la transacción y podemos consultar quién tiene la cuenta (solo veremos las de nuestra empresa por RLS).
- **Interfaz de errores y `errors.Is`/`errors.As`.** Los errores de dominio son valores o tipos (`ErrAccountInUse`); el adaptador HTTP los traduce a códigos con `errors.As`. Un tipo de error puede llevar datos (por ejemplo el `inbox_id` de la bandeja de la misma empresa).
- **`crypto/cipher` AEAD.** `cipher.NewGCM(block)` devuelve un `cipher.AEAD` con `Seal` y `Open`: cifra y firma a la vez; `Open` falla si cambió un solo bit o el AAD. Nunca se reutiliza un nonce con la misma clave: se genera aleatorio por cifrado (`crypto/rand`).
- **Composition root.** `internal/bootstrap` es el único sitio que sabe qué módulos y proveedores existen y los conecta; los módulos solo reciben lo que necesitan por `Deps`.
- **Transacción en el `ctx`.** `tx.WithTenant` guarda la transacción abierta en el `context.Context`; los repositorios la recuperan con `tx.From(ctx)`. Por eso `inboxes` puede llamar a `integrations.ConnectTx(ctx, …)` y ambos escriben **en la misma transacción** sin que `integrations` conozca a `inboxes`.

## 2. Dependencias nuevas

Ninguna (biblioteca estándar `crypto/*`, `encoding/base64`; sqlc, oapi-codegen, River y Testcontainers ya existen). ADR-0040 cubre el cifrado.

**Verificar al implementar** (no comprobado al escribir el plan):
1. Que `INSERT … ON CONFLICT (provider, external_id) WHERE status = 'active' DO NOTHING` infiere el índice parcial y **detecta filas de otras empresas bajo `FORCE RLS`** (DO NOTHING no exige política `SELECT`). Si no, se captura el `23505`, se hace rollback y se consulta en una transacción nueva (el resultado de cara al usuario es el mismo).
2. Que el `ON DELETE CASCADE` de `inbox_members → memberships` borra bajo `FORCE RLS` cuando lo dispara el `DELETE` de la membresía hecho por `tenancy` con `omni_app` (las comprobaciones y acciones de integridad referencial no pasan por RLS; el test lo demuestra).
3. Que oapi-codegen en modo strict genera bien el `oneOf`/`nullable` de `Connection` (campos solo-admin). Si no, `Connection` con campos `omitempty` y dos respuestas (`ConnectionSummary`, `ConnectionDetail`) en un `oneOf`, o un solo objeto con campos opcionales.
4. Que `citext` está disponible en la migración (lo usa ya `invitations`, 0004).

## 3. Contrato (T9)

`contracts/openapi/paths/inboxes.yaml`, `schemas/inboxes.yaml` (tag `inboxes`), con los endpoints de spec §7:
`listProviders`, `listInboxes`, `createInbox`, `getInbox`, `updateInbox`, `listInboxMembers`, `addInboxMembers`, `removeInboxMember`, `disconnectInbox`, `reconnectInbox`, `archiveInbox`. Esquemas: `Provider`, `ProviderField`, `Inbox`, `Connection`, `CreateInboxRequest`, `UpdateInboxRequest`, `ReconnectRequest`, `InboxMember`, `InboxMemberList`, `AddMembersRequest`. Los `code` de la spec se documentan en cada respuesta; `409`/`422`/`503` reutilizan `responses/errors.yaml`. Las rutas usan el 403 `TenantForbidden` (suite de aislamiento). `credentials` y `config` son `additionalProperties: {type: string}` con `maxProperties`.
Handlers generados en `internal/modules/inboxes/adapters/http/oapi.gen.go` (mismo `cfg.yaml` que `tenancy`). `make gen`.
El contrato **no** se fusiona antes que sus handlers (T9). **CSRF:** todas las rutas exigen sesión y token CSRF completo; no se añade ninguna a `publicAuthRoutes`.
Cliente Orval y MSW: los genera `make gen`; no se editan.

## 4. Datos (T3)

Migración `migrations/20261212120000_create_inboxes_and_connections.sql` con el esquema exacto de spec §8, plantilla RLS de `/db-migration` en las tres tablas, `CHECK` de coherencia de la conexión y los índices únicos parciales. `Down` en orden inverso (`inbox_members`, `inboxes`, `channel_connections`).

Consultas sqlc:
- `db/queries/integrations/connections.sql`: `InsertConnection` (`ON CONFLICT (provider, external_id) WHERE status = 'active' DO NOTHING RETURNING *`), `GetConnection`, `GetActiveByWebhookHash` (`WHERE webhook_token_hash = $1 AND status = 'active'`), `GetActiveByAccount` (visible solo en la empresa), `DisconnectConnection` (`UPDATE … SET status='disconnected', credentials_enc=NULL, webhook_token_enc=NULL, webhook_token_hash=NULL, key_id=NULL, disconnected_at=$now, updated_at=$now WHERE id=$1 AND status='active' RETURNING`), `ReactivateConnection` (`… SET status='active', … WHERE id=$1 AND status='disconnected' RETURNING`, también con `ON CONFLICT` no aplica a `UPDATE`: el choque sale como `23505` y se captura; ver §6), `ListConnectionsByIDs` (para el resumen de bandejas), `GetConnectionSecrets` (`credentials_enc`, `webhook_token_enc`, `key_id`).
- `db/queries/inboxes/inboxes.sql`: `InsertInbox`, `GetInbox`, `GetInboxForUpdate`, `GetInboxForShare`, `GetInboxByConnection`, `ListInboxesAdmin` (todas las no archivadas, o con archivadas), `ListInboxesForUser` (join con `inbox_members` por `(tenant_id, user_id)`), `UpdateInbox` (`… WHERE id=$1 AND version=$2 AND archived_at IS NULL RETURNING`), `ArchiveInbox`, `CountActiveInboxes`, `LockTenant` (el `SELECT … FOR UPDATE` sobre `tenants`; **es una consulta de `tenancy`**: `inboxes` la pide por la API pública de `tenancy`, ver T4, y no lee su tabla).
- `db/queries/inboxes/members.sql`: `AddMembers` (`INSERT … SELECT unnest($3::uuid[]) … ON CONFLICT DO NOTHING`), `RemoveMember`, `ListMembers` (solo `inbox_members`; los nombres y el rol se piden a `identity` y `tenancy`), `IsMember`, `MemberUserIDs`, `CountMembers`.
- `sqlc.yaml` gana los bloques de `integrations` e `inboxes` (mismo patrón que `tenancy`). Tiempos con `$now` de `platform/clock`.

## 5. Plataforma y configuración (T1)

- **`internal/platform/credcrypt`:** `type Keyring`, `NewKeyring(spec string) (*Keyring, error)` (parsea `id:base64,id:base64`; ids 1–32767 únicos, 32 bytes cada clave, mínimo una), `(*Keyring).Seal(plaintext, aad []byte) (blob []byte, keyID int16, err error)` y `(*Keyring).Open(blob, aad []byte, keyID int16) ([]byte, error)`. Formato del blob: `0x01 ‖ nonce(12) ‖ ciphertext‖tag`. Errores tipados: `ErrUnknownKey`, `ErrDecrypt` (sin detalle del contenido; test de que `Error()` nunca incluye el texto en claro). AAD de longitud fija (16 + 16 bytes crudos + propósito) y el byte de versión autenticado. Paquete sin dependencias de módulos.
- **`platform/config`:** `Secrets` (campo `Keyring`) cargado en `LoadFrom`: obligatorio y válido en `api`, `worker` y `all` en `production`; en `development`/`test` sin variable → clave fija conocida (`devSecretsKey`) y la clave fija **se rechaza** en `production`. Mensajes de error sin imprimir claves. `RoleCLI`/`RoleMigrate` no lo exigen.
- Documentación: `docs/guides/LOCAL_SETUP.md` (tabla de variables), `docker-compose.yml` (`SECRETS_ENCRYPTION_KEYS: ${SECRETS_ENCRYPTION_KEYS:-}`) y el fichero de ejemplo de entorno del repo si lo hay (se comprueba al implementar). El arranque real (`cmd/omni` y `bootstrap`) falla con mensaje claro sin clave en producción: lo cubre un test de arranque, no solo el de `config`. `make bootstrap`, si genera `.env`, crea una clave nueva con `openssl rand -base64 32`.

## 6. Módulo `integrations` (T4, T5, T6)

Estructura de `internal/modules/integrations`: `integrations.go` (API pública), `module.go`, `domain/` (`Connection`, estados, token de webhook, `ProviderAccount`, errores), `app/` (casos de uso + `ports.go`), `adapters/postgres/` (+ `sqlcgen`). **Sin `adapters/http`**: no expone endpoints; los usa `inboxes`. Bloques de depguard en `.golangci.yml` (`/new-module`).

**API pública** (`integrations.go`):
```go
type Provider interface {
    Key() string
    Fields() []Field
    Normalize(config, credentials map[string]string) (Account, error) // sin red
    Verify(ctx context.Context, a Account) error // red; ErrRejected | ErrUnavailable
}
type Account struct{ ExternalID string; Config map[string]string; Credentials map[string]string }
func (m *Module) RegisterProvider(Provider) error  // solo al arrancar; clave duplicada → error
func (m *Module) Providers() []ProviderInfo
func (m *Module) Prepare(ctx, provider string, config, credentials map[string]string) (Prepared, error) // Normalize + comprobación previa; Verify va aparte
func (m *Module) Verify(ctx, Prepared) error
func (m *Module) ConnectTx(ctx, Prepared, createdBy uuid.UUID) (Connection, error)      // en la tx del ctx
func (m *Module) DisconnectTx(ctx, connectionID uuid.UUID) error                        // idempotente
func (m *Module) ReconnectTx(ctx, connectionID uuid.UUID, Prepared) (Connection, error)
func (m *Module) Get(ctx, id uuid.UUID) (Connection, error)
func (m *Module) Details(ctx, id uuid.UUID) (ConnectionDetails, error)                   // config, credentials_set, webhook_url (solo admin; el llamador comprueba el permiso)
func (m *Module) ResolveWebhook(ctx, token string) (Connection, error)                   // abre su propia tx con el id de empresa del token
var ErrNotFound, ErrRejected, ErrUnavailable, ErrExternalIDMismatch error
type ErrAccountInUse struct{ SameTenantConnectionID uuid.UUID } // Nil = otra empresa
```
- **Orden de llamadas en crear** (lo orquesta `inboxes`): `Prepare` (normaliza y hace la comprobación previa con una lectura corta propia `tx.WithTenant`, sin red, que termina antes de seguir) → `Verify` (red, 10 s, recibe un `ctx` **sin** transacción) → `tx.WithTenant { LockTenantTx → contar → ConnectTx → InsertInbox → AddMembers }`. Orden de bloqueos en todos los casos de uso: empresa → bandeja → conexión (el bloqueo de la empresa se toma después de `Verify`, nunca antes). `ConnectTx` genera `id`, token de webhook (`id empresa ‖ 32 bytes aleatorios`), cifra credenciales y token con AAD `tenant_id ‖ connection_id ‖ propósito`, hace `InsertConnection … DO NOTHING RETURNING`; cero filas → consulta `GetActiveByAccount` (RLS: solo ve la propia) y devuelve `ErrAccountInUse{ConnectionID}` (cero si es de otra empresa); `inboxes` traduce el `ConnectionID` a `inbox_id` con `ByConnection`, porque `integrations` no conoce las bandejas.
- **Reactivar** es un `UPDATE`, que no admite `ON CONFLICT DO NOTHING`: un choque sale como `23505` sobre `channel_connections_active_account`, que aborta la transacción. Por eso el `UPDATE` va dentro de un `SAVEPOINT` (en pgx, `tx.Begin(ctx)` sobre una transacción abierta crea uno): al fallar se hace rollback **al savepoint**, se consulta `GetActiveByAccount` y se devuelve `ErrAccountInUse{ConnectionID}`; el llamador deshace después la transacción entera (estado igual que antes).
- El **descifrado** vive solo en `app/` de `integrations` (`openCredentials`), sin método público en esta spec. `Details` descifra solo el token de webhook para construir la URL y, si falla (`ErrUnknownKey`/`ErrDecrypt`), devuelve la URL vacía y registra un error sin datos; solo se llama para `GET /inboxes/{id}`, creación y reconexión, nunca para las listas. `ResolveWebhook` rechaza antes de abrir transacción los tokens de longitud o base64 inválidos.
- Logs de seguridad y métricas como spec §10 (`security_log.go`, `metrics.go`, patrón de `tenancy`). `Verify` se envuelve en un span y mide su duración; los errores del proveedor se recortan a `ErrRejected`/`ErrUnavailable` sin texto del proveedor.
- **Proveedor de desarrollo** `integrations/devprovider` (`dev_fake`): campos `account` (config, requerido) y `token` (secret, requerido); `Verify` falla con `ErrRejected` si `token == "invalid"` y con `ErrUnavailable` si `token == "down"`. Lo registra `bootstrap` **solo si `cfg.Env != Production`** (la regla depguard solo cubre `internal/modules/**`, así que `bootstrap` puede importar el subpaquete; se comprueba a mano); sirve a los E2E y a `make dev`. En producción el registro queda vacío hasta la 0009. Los tests de integración registran su propio fake con el mismo patrón.

## 7. Módulo `inboxes` (T7, T8)

Estructura: `inboxes.go`, `module.go`, `domain/` (`Inbox`, `ReplyPolicy`, `SenderNameStyle`, validación de nombre y ajustes, límites), `app/` (casos de uso y `ports.go`), `adapters/{postgres,http}`.
- **Dependencias (solo paquetes raíz):** `integrations` (conexiones), `tenancy` (permisos: `Authorize`; bloqueo de la empresa para contar; roles de personas) e `identity` (`UsersByIDsTx`).
- **API pública** (`inboxes.go`): `Get`, `ByConnection`, `IsMember`, `MemberUserIDs`, `Policy` (spec §8), además de los tipos de `Inbox`. Todos bajo la transacción de empresa del `ctx`.
- **Casos de uso:** `Create`, `List`, `Get`, `Update`, `ListMembers`, `AddMembers`, `RemoveMember`, `Disconnect`, `Reconnect`, `Archive`, `Providers` (delegado). Cada uno: `Authorize` → validación → (red si toca) → `tx.WithTenant`.
  - **Visibilidad:** `List` usa `ListInboxesAdmin` si el rol es admin y `ListInboxesForUser` si no; `Get`/`Update`/… de una bandeja ajena → `ErrNotFound`. El resumen de conexión (`ConnectionSummary`) para no-admin omite id externo, configuración y URL.
  - **`Archive`:** `GetInboxForUpdate` → `DisconnectTx` → `ArchiveInbox` en una transacción. **`Reconnect`** hace `GetInboxForUpdate` como primer paso y comprueba `archived_at` y el estado de la conexión bajo ese bloqueo (mismo orden que `Archive`, sin interbloqueo). **`AddMembers`** usa `GetInboxForShare` y rechaza una bandeja archivada. **`Disconnect`** lee la bandeja antes (404 si no existe o es ajena) y es idempotente.
  - **`Create`:** límite de 100 con `tenancy.LockTenantTx(ctx)` (función pública de `tenancy`, T2) y `CountActiveInboxes`.
  - **Miembros:** `AddMembers` captura la violación de FK (`23503`) → `ErrInvalidMember` (rollback de toda la petición). Roles para `ListMembers` por `tenancy.RolesByUsersTx`.
- Nombre único: `23505` sobre `inboxes_name` → `ErrNameTaken`; en `Create` el `INSERT` de la conexión ya se hizo en la misma transacción: se hace rollback y la conexión **no** queda creada (el estado final es el de antes).

## 8. HTTP y bootstrap (T9)

- `adapters/http/handler.go` implementa la interfaz generada; `ToHTTP(err)` traduce errores de dominio a `httpx.Error` (mismos `code` de la spec). Rate limit `inboxes.connect` (10/h por empresa) en `inboxes.RateLimits()` y sumado en `bootstrap` junto a identity y tenancy.
- `bootstrap`: construye `integrations` e `inboxes`, registra `devprovider` si no es producción (y los proveedores extra de `Options`, para tests: `bootstrap.Options{Providers: …}` o campo en `testkit.Env`), monta las rutas. Ningún worker nuevo.
- Permisos: `PermInboxesRead`, `PermInboxesManage` en `tenancy/domain/role.go` y reexportados en `tenancy.go`. `inboxes.read` lo tienen los tres roles; `inboxes.manage` solo admin.

## 9. Frontend (T12, T13, T14)

`web/apps/dashboard/src/modules/inboxes` con la anatomía de ADR-0036: `domain/` (tipos, errores, `ReplyPolicy`), `ports/inboxes-api-port.ts`, `adapters/http-inboxes-api-adapter.ts` (cliente Orval), `application/use-cases/`, `presentation/{pages,components,hooks,view-models}` y `routes.ts`; DI manual en `shared/di`. Componentes de shadcn/ui (`dialog`, `tabs`, `form`, `select`, `alert-dialog`, `command` para buscar miembros). Textos en i18n (`es`/`en`) con las claves `inboxes.*` y `providers.<provider>.fields.<campo>`; test de i18n que falla si falta una clave. Comprueba el permiso para mostrar acciones; el servidor decide. Rutas bajo Ajustes del shell de la 0006.

## 10. Tests (T10, T11, T15)

- `tests/isolation/inboxes.go` e `integrations.go` (añadidos a `Modules()`): operaciones, `Seed` (`ConnectionID`, `InboxID`, un miembro) y ataques especiales (spec §11); `Company.IDs()` incluye los ids nuevos.
- Concurrencia con `/concurrency-test` en `internal/modules/inboxes/concurrency_integration_test.go` (el módulo de entrada): las 8 filas de spec §6 que dependen de PostgreSQL.
- E2E Playwright (`web/apps/dashboard/e2e/inboxes.spec.ts`) con `dev_fake` y `APP_ENV=development`.
- Docs en el mismo PR de implementación: `DOMAIN_MODEL.md`, `MULTITENANCY_SECURITY.md` §6 y la tabla de §9, `LOCAL_SETUP.md`.

## 11. Riesgos y mitigaciones

| Riesgo | Mitigación |
|---|---|
| Verificar con el proveedor dentro de una transacción | `Prepare` y `Verify` no reciben `ctx` con tx; el fake de test comprueba `tx.From(ctx)` falla; `Verify` solo se llama desde casos de uso antes de `WithTenant` |
| Doble alta de la misma cuenta | Índice parcial + `DO NOTHING`; test de concurrencia con dos empresas |
| Fuga de la existencia de una cuenta en otra empresa | Cuerpo y código fijos de `external_id_in_use`; test de igualdad de respuestas |
| Secretos en logs, errores o trazas | Tipos con `String()`/`LogValue()` que redactan; `Verify` no devuelve texto del proveedor; test que busca el secreto en los logs de una creación |
| Pérdida de la clave de cifrado | ADR-0040 y guía de backups (0034); rotación (0017) |
| `inboxes` lee tablas de otros módulos | Nada de `JOIN` con `memberships`: roles por API de `tenancy`; la FK es solo de integridad |
| El registro de proveedores como estado global | Se llena en `bootstrap` antes de servir; `RegisterProvider` después de `Start` devuelve error; sin globales (instancia del `Module`) |
| Spec 0007 necesita la conexión antes de que esté la UI | La `Seed` y `integrations.Get` quedan en T3/T5/T10, antes del frontend |
| Tareas intermedias dejan `make check` o `make test-int` en rojo | Contrato, declaraciones de aislamiento y handlers van juntos (T9); T3 siembra las tablas con SQL antes de que haya API |
| El token del webhook acaba en logs, trazas o métricas por la ruta | Plantilla de ruta en el log de acceso, trazas y métricas, con test en T9 (el endpoint real llega en la 0010) |
