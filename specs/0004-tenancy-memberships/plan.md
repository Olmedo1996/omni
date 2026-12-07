# 0004 · Plan técnico

Spec: [spec.md](spec.md) · ADRs: 0003, 0004, 0006, 0008, 0016, 0017, 0018, 0020, 0023, 0030, 0031, 0034, 0036, **0037** · Fecha: 2026-12-07

## 1. Enfoque

Primero las dos piezas de plataforma que pide ADR-0037 (`tx.ForUser` y la excepción del test de esquema) y la empresa activa en la sesión. Después, la API "en la misma transacción" que `identity` expone a `tenancy`. Luego el módulo `tenancy` de dentro hacia fuera: dominio (roles, permisos, token, código de instalación) → casos de uso → repositorios sqlc → middleware de empresa y handlers → job de invitación → `/setup`, CLI y empresa de desarrollo. El frontend trabaja contra los mocks MSW del contrato. Lo que no pide la spec queda fuera.

Conceptos nuevos (para Diego):
- **Middleware de empresa**: una función que se ejecuta antes de cada handler. Lee la empresa activa de la sesión, comprueba la membresía y deja la empresa y el rol en el `context.Context` de Go (un "bolsillo" que viaja con la petición). Los handlers nunca leen la empresa de la URL ni del cuerpo.
- **`SELECT … FOR UPDATE`**: bloquea una fila hasta que termina la transacción. Si dos admins intentan a la vez quitar al último admin, el segundo espera al primero y luego ve el resultado: por eso nunca quedan cero.
- **Concurrencia optimista (`version`)**: cada guardado dice "esto lo cambié a partir de la versión 3". Si mientras tanto otro guardó la 4, el `UPDATE … WHERE version = 3` no toca ninguna fila y respondemos 409.
- **Política RLS por persona**: una regla de PostgreSQL que deja leer las filas de `memberships` cuyo `user_id` coincide con `app.user_id` de la transacción. Solo lectura (ADR-0037).

## 2. Dependencias nuevas

Ninguna. Se reutilizan `platform/mail` (go-mail), River, `redis_rate`, Testcontainers con Mailpit (0003).

**Verificar al implementar** (no comprobado al escribir el plan): que `CREATE POLICY … FOR SELECT` sin `WITH CHECK` aparece en `pg_policies` con `with_check` nulo (el test de esquema lo usa); que el modo strict de oapi-codegen genera bien los `oneOf` de respuesta de `/me/tenants` (si no, objeto plano con `active_tenant_id` nullable).

## 3. Contrato (T1)

`contracts/openapi/paths/tenancy.yaml` con los endpoints de spec §7 (tag `tenancy`); `schemas/tenancy.yaml` con `Role`, `Tenant`, `UpdateTenantRequest` (con `version` obligatorio), `ActiveTenant`, `TenantMembership`, `TenantMembershipList` (`items`, `active_tenant_id` nullable), `CreateTenantRequest`, `SetActiveTenantRequest`, `Member`, `MemberList`, `UpdateMemberRequest`, `Invitation`, `InvitationList`, `CreateInvitationRequest`, `InvitationTokenRequest`, `InvitationPreview`, `AcceptNewRequest`, `SetupStatus`, `SetupRequest`. Respuesta común nueva `Conflict` (409 con `code`). Los `code` de la spec se documentan en cada respuesta. Handlers generados en `internal/modules/tenancy/adapters/http/oapi.gen.go` (mismo `cfg.yaml` que identity). `make gen`.

**CSRF:** `bootstrap.publicAuthRoutes` gana `POST /api/v1/invitations/preview`, `/api/v1/invitations/accept-new` y `/api/v1/setup` (solo comprobación de origen, como login). `TestPublicAuthRoute_CoversTheContract` se amplía para recorrer también esas rutas sin sesión del contrato. `POST /invitations/accept` exige sesión y token CSRF completo.

## 4. Datos (T3)

Migración `migrations/<ts>_create_tenancy_tables.sql` con el esquema de spec §8, plantilla RLS de `/db-migration` en `memberships` e `invitations`, y además en `memberships`:
```sql
CREATE POLICY memberships_read_own ON memberships FOR SELECT
  USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid);
```
`installation` con su única fila (`INSERT … VALUES (true, NULL)`). `sessions.active_tenant_id` (columna de identity aunque la añada esta migración; sus consultas viven en `db/queries/identity`) con FK `ON DELETE SET NULL` e índice `(user_id, active_tenant_id) WHERE active_tenant_id IS NOT NULL` (para vaciarla al quitar un miembro). `Down` en orden inverso.

Consultas sqlc en `db/queries/tenancy/`:
- `tenants.sql`: `InsertTenant`, `GetTenant`, `LockTenant` (`SELECT id FROM tenants WHERE id = $1 FOR UPDATE`), `UpdateTenant` (`… SET …, version = version + 1 WHERE id = $1 AND version = $2 RETURNING *`), `UpsertDevTenant` (`ON CONFLICT (id) DO NOTHING`).
- `memberships.sql`: `InsertMembership` (`ON CONFLICT (tenant_id, user_id) DO NOTHING RETURNING`), `GetMembership`, `ListMembers`, `UpdateRole`, `DeleteMembership`, `CountAdmins`, `TouchLastUsed`, `ListMyMemberships` (une con `tenants`; se usa dentro de `tx.ForUser`, filtra igualmente `WHERE m.user_id = $1`). El límite diario de creación va en Valkey (§6), sin consulta.
- `invitations.sql`: `InsertInvitation`, `RevokeExpiredOpen(tenant, email, now)`, `GetInvitation`, `ListOpenInvitations`, `GetInvitationByTokenHash`, `SetInvitationToken` (`WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL RETURNING`), `ExtendInvitation` (resend), `RevokeInvitation`, `ConsumeInvitation` (`UPDATE … SET accepted_at, accepted_by WHERE token_hash = $1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > $now RETURNING …`).
- `installation.sql`: `GetInstallation`, `CompleteSetup` (`UPDATE installation SET setup_completed_at = $now WHERE setup_completed_at IS NULL RETURNING true`), `MarkSetupDone` (el mismo `UPDATE` con su `WHERE`, sin exigir fila: tras la primera empresa no toca ni bloquea la fila, así las creaciones no se serializan).

Consultas sqlc en `db/queries/identity/sessions.sql` (dueño identity): `GetActiveSessionByTokenHash` devuelve también `active_tenant_id`; nuevas `SetActiveTenant(session_id, user_id, tenant_id)` y `ClearActiveTenant(user_id, tenant_id)`.

Tiempos con `$now` de `platform/clock`. Repos sobre `tx.From(ctx)`.

## 5. Plataforma e identity (T2, T4)

- **`platform/tx.ForUser(ctx, reason, fn)`** (T2): transacción sin empresa con `set_config('app.user_id', <usuario>, true)`, donde el usuario sale **siempre** de `auth.PrincipalFrom(ctx)` (ADR-0037: nunca un parámetro; `platform/tx` puede importar `platform/auth`, que no importa `tx`). Sin principal → `tx.ErrNoPrincipal` sin tocar la BD. Mismas reglas de anidamiento que `WithoutTenant` (estado `global` con `user` fijado; anidar dentro de `WithTenant` → `ErrScopeMismatch`). Log de `reason` y atributo de span como `WithoutTenant`.
- **Test de esquema** (T2): `rlsViolations` acepta, solo en las tablas de `userScopedTables = {"memberships"}`, políticas con `cmd = 'SELECT'`, `with_check` nulo y `qual` con `app.user_id`. Cualquier otra política sin `app.tenant_id` sigue fallando, y la regla existente que exige una política con `app.tenant_id` en `USING` y `WITH CHECK` sigue aplicándose también a esas tablas. Test nuevo con una tabla temporal que añade una política `FOR ALL` por `app.user_id` → violación.
- **`platform/auth.Principal`** (T2) gana `ActiveTenantID uuid.UUID` (Nil = ninguna).
- **identity** (T4), API pública nueva en `identity.go`, todas documentadas como "en la transacción de `ctx`" (no abren la suya: valen dentro de `tx.WithTenant` de tenancy porque las tablas de identity son globales):
  - `PreparePassword(ctx, email, password) (PreparedPassword, error)`: valida con la política de la 0003 y calcula el hash (semáforo incluido). **Fuera** de cualquier transacción. Errores de validación tipados (mismos `code`).
  - `CreateUserTx(ctx, NewUser{Email, DisplayName, Locale, TimeZone}, PreparedPassword) (userID, error)`: crea el usuario confirmado + identidad `local`; si el email ya existe (confirmado o no) → `identity.ErrAccountExists`. Lo usa `/setup`.
  - `CreateOrClaimUserTx(…)`: igual, pero si existe **sin confirmar** fija la contraseña, lo confirma, revoca sus sesiones e invalida sus tokens (como el reset; la invitación prueba el buzón); confirmado → `ErrAccountExists`. Lo usa `accept-new`.
  - `EnsureDevUser` pasa a devolver el id del usuario (lo necesita `EnsureDevTenant`).
  - El hash ficticio del login (Argon2) se calcula de forma perezosa (`sync.Once`) para que construir el módulo en la CLI no cueste 19 MiB.
  - `AccountState(ctx, email) (AccountState, error)` (`none|unverified|verified`), en su propia transacción global.
  - `UsersByIDsTx(ctx, ids) (map[uuid.UUID]UserSummary, error)` (nombre, email, verificado) y `UserIDByEmailTx(ctx, email) (uuid.UUID, bool, error)`.
  - `SetActiveTenantTx(ctx, sessionID, userID, tenantID)` y `ClearActiveTenantTx(ctx, userID, tenantID)`.
  - `Authenticate` devuelve `ActiveTenantID` en el `Principal`.
  - El usuario de desarrollo no cambia; la empresa demo la crea tenancy (T10).

`tenancy` importa solo el paquete raíz `identity` (depguard). `identity` no importa `tenancy` (sin ciclos).

## 6. Módulo tenancy · backend (T5–T10)

```text
internal/modules/tenancy/
  tenancy.go         API pública: Module, Middleware (empresa del ctx), Authorize(ctx, Permission) (Member, error),
                     RoleFrom(ctx), permisos exportados, RateLimits(), AddWorkers(), EnsureDevTenant, CreateTenantCLI
  module.go          cableado
  domain/            role.go (Role, Permission, matriz), tenant.go (nombre, idioma, zona horaria, version),
                     invitation.go (estados, TTL 7 días), token.go (codificar/decodificar empresa+secreto),
                     setup.go (código de instalación), errors.go
  app/               ports.go, active_tenant.go, create_tenant.go, settings.go, members.go, invitations.go,
                     accept.go, setup.go, send_invitation.go, dev_tenant.go, security_log.go, metrics.go
  adapters/postgres/ repos sqlc
  adapters/http/     handler.go (strict), errores de dominio → httpx.Error
  adapters/jobs/     worker tenancy.send_invitation
  adapters/mail/     plantillas es/en de la invitación
```

El paquete raíz se llama `tenancy` igual que `platform/tenancy`: dentro del módulo se importa la de plataforma con alias `ptenancy`.

**Middleware de empresa** (T6, montado en `bootstrap` después de `auth.Middleware` **y de CSRF**, así una petición rechazada por CSRF no escribe nada):
- Sin principal o sin `ActiveTenantID` → sigue sin empresa.
- Con `ActiveTenantID`: `ctx' = ptenancy.WithTenantID(ctx, id)`; `tx.WithTenant(ctx') { GetMembership(id, user) }`.
  - Hay membresía → sigue con `ctx'` + rol (`tenancy.RoleFrom`) y atributos de span.
  - No hay → `tx.WithoutTenant("tenancy.clear_stale_active_tenant") { identity.ClearActiveTenantTx }` y sigue **sin** empresa, con el `Principal` del `ctx` reescrito con `ActiveTenantID = uuid.Nil` (así `GET /me/tenants` de esa misma petición no devuelve la empresa vieja).
  - Error de BD → 503.
- Los handlers con empresa llaman `tenancy.Authorize(ctx, perm)`: sin empresa → 403 `no_active_tenant`; sin permiso → 403 `forbidden`. Las specs siguientes usan la misma función.

**Flujo de transacciones** (todo con `reason` fijo):
- **Mis empresas:** `tx.ForUser("tenancy.list_my_tenants", user) { ListMyMemberships }`.
- **Fijar empresa activa:** primero `ForUser { GetMyMembership(id) }` (el id del navegador solo se usa como filtro de una lectura de las membresías propias); sin membresía → 404 `not_found` (empresa inexistente da lo mismo). Con membresía, ese id ya está validado: `WithTenant(id) { TouchLastUsed; identity.SetActiveTenantTx }`.
- **Crear empresa:** rate limit (`tenancy.create_per_user`, 5/24 h) → validar → id nuevo → `WithTenant(nuevo) { InsertTenant; InsertMembership(admin); MarkSetupDone; identity.SetActiveTenantTx }` → 201. Email no confirmado → 403 `email_not_verified` (dato de `identity.UsersByIDsTx`).
- **Último admin** (cambiar rol, quitar, salir): `WithTenant { LockTenant; GetMembership(actor)` y, salvo en salir, exigir que siga siendo `admin` (un admin degradado con una petición en curso no actúa); `GetMembership(target); si es admin y deja de serlo: CountAdmins ≤ 1 → ErrLastAdmin; UpdateRole | DeleteMembership; si se borra: identity.ClearActiveTenantTx(target, tenant) }`.
- **Ajustes:** `WithTenant { UpdateTenant … WHERE version = $v }`; 0 filas → `version_conflict`.
- **Invitar:** rate limit (`tenancy.invite_per_tenant`, 50/h, clave = empresa) → validar email → `WithTenant { identity.UserIDByEmailTx(email)`; si existe y `GetMembership` lo encuentra → `already_member`; `RevokeExpiredOpen`; `InsertInvitation … ON CONFLICT (tenant_id, email) WHERE accepted_at IS NULL AND revoked_at IS NULL DO NOTHING RETURNING` (sin fila → `invitation_pending`, sin abortar la tx); `jobs.InsertTx(send_invitation) }` → 201. identity expone para esto `UserIDByEmailTx(ctx, email) (uuid.UUID, bool, error)`.
- **Worker `send_invitation`** (args `{tenant_id, invitation_id}`, `TenantArgs`, único por args, cola `email`, 8 intentos): usa la empresa que el middleware de jobs pone en el `ctx` desde los metadatos; si no coincide con `args.TenantID()` → `river.JobCancel` (sin reintentos). `WithTenant { GetInvitation (si no está abierta → fin); genera token; SetInvitationToken; carga nombre de empresa, idioma e invitador }` → commit → render → `mail.Sender.Send` fuera de la tx.
- **Reenviar:** `WithTenant { ExtendInvitation (abierta, expires_at = now+7d, last_sent_at) ; jobs.InsertTx }`. No vacía `token_hash`: el enlace anterior deja de valer cuando el worker guarda el nuevo; si ya hay un envío pendiente, River lo deduplica y no sale un segundo correo. **Revocar:** `RevokeInvitation` idempotente.
- **Preview:** rate limit IP → `token.Decode` → `WithTenant(token.tenant) { GetInvitationByTokenHash (abierta y no caducada); tenant; invitador }` → `identity.AccountState(email)` en su propia tx.
- **Accept (con sesión):** `WithTenant(token.tenant) { ConsumeInvitation; email de la invitación == email del usuario (UsersByIDsTx) si no → rollback + invitation_email_mismatch; InsertMembership ON CONFLICT DO NOTHING; TouchLastUsed; identity.SetActiveTenantTx }`.
- **Accept-new:** `identity.PreparePassword` (fuera de tx) → `WithTenant(token.tenant) { ConsumeInvitation; identity.CreateOrClaimUserTx(email de la invitación); InsertMembership }`. `ErrAccountExists` → rollback (la invitación sigue abierta) → 409.
- **Setup:** rate limit IP → `domain.CheckSetupCode` (tiempo constante) → `PreparePassword` → `WithTenant(nuevo) { CompleteSetup (0 filas → setup_done); identity.CreateUserTx (email existente → account_exists, rollback); InsertTenant; InsertMembership(admin) }`. Como dice la spec, `/setup` nunca reclama una cuenta existente: no hay prueba de buzón.
- **Código en el log:** `bootstrap.Build` (roles `api`/`all`) llama `tenancy.LogSetupCodeIfPending(ctx)` → `WithoutTenant("tenancy.setup_status") { GetInstallation }`; si pendiente, `logger.Warn("installation not configured", "setup_url", …, "setup_code", …)`. Única línea de log con el código.
- **CLI `omni tenant create`:** `cmd/omni` gana el subcomando y `config` el rol `cli`, que solo exige `DATABASE_URL` (nada de HTTP, SMTP, Valkey ni `AUTH_SECRET`) y no migra. Construye identity y tenancy con dependencias mínimas y llama `tenancy.CreateTenantCLI`, que en **una** `WithTenant(nuevo)` busca el usuario (`identity.UserIDByEmailTx`; si no existe → error claro y rollback), inserta empresa y membresía admin y `MarkSetupDone`. Probado en `main_test.go` (argumentos) y en integración.
- **Empresa demo:** en desarrollo, después de `EnsureDevUser`, `EnsureDevTenant(ctx, devUserID)` con `DevTenantID` fijo: `WithTenant(DevTenantID) { UpsertDevTenant; InsertMembership(admin) ON CONFLICT DO NOTHING; MarkSetupDone }`.

**IP del cliente:** `httpx.ClientIP(r, cfg.TrustedProxies)` (ya en `platform/httpx`) para los límites por IP y el HMAC de IP en logs.

**Cabeceras:** `Cache-Control: no-store` se amplía en `httpx` a `/api/v1/tenant*`, `/api/v1/tenants`, `/api/v1/invitations/*` y `/api/v1/setup` (T6).

**Rate limits** (`tenancy.RateLimits()`, se suman a los de identity en el `KeyedLimiter` de bootstrap): `tenancy.create_per_user` 5/24 h, `tenancy.invite_per_tenant` 50/h, `tenancy.invitation_ip` 20/15 min, `tenancy.setup_ip` 10/15 min.

**Logs de seguridad:** mismo patrón que identity (`securityLog` que solo acepta ids, roles y resultado). El email de una invitación nunca se registra.

## 7. Frontend (T12–T14)

Módulo `web/apps/dashboard/src/modules/tenancy` (ADR-0036):
- `domain/`: `Role`, `can(role, permission)` (misma matriz que el backend, solo para mostrar u ocultar), `TenantSummary`, `Member`, `Invitation`, errores (`LastAdmin`, `VersionConflict`, `InvitationPending`, `AlreadyMember`, `InvalidToken`, `EmailMismatch`, `AccountExists`, `NoActiveTenant`, `SetupDone`, `InvalidSetupCode`, `TenantCreationDisabled`).
- `ports/tenancy-api-port.ts`, `adapters/http-tenancy-api-adapter.ts` (funciones generadas; `code` → error de dominio).
- `application/use-cases/`: `list-my-tenants`, `ensure-active-tenant` (elige la más reciente si la sesión no tiene), `switch-tenant`, `create-tenant`, `get-tenant`, `update-tenant`, `list-members`, `change-role`, `remove-member`, `leave-tenant`, `list-invitations`, `invite`, `resend-invitation`, `revoke-invitation`, `preview-invitation`, `accept-invitation`, `accept-invitation-new`, `get-setup-status`, `run-setup`.
- `presentation/routes.ts`: `createTenancyRoutes({ root, authenticated })`: `/invite` y `/setup` bajo `root`; `/welcome` bajo el layout autenticado de identity; una ruta de layout sin path **`tenantLayout`** con `beforeLoad` → `ensure-active-tenant` (sin empresas → `/welcome`), y bajo ella `/settings/general` y `/settings/members`. `identity` exporta su layout autenticado y acepta un padre para su `/` (la página de inicio pasa a estar bajo `tenantLayout`); `app/routes/index.ts` compone el árbol, sin lógica.
- **Sin ciclos entre módulos:** identity no importa tenancy ni al revés. El `AuthenticatedLayout` de identity acepta un *slot* (`headerSlot`) que rellena `app/routes/index.ts` con el `TenantSwitcher` de tenancy (la cabecera real llega con la 0006). Lo que tenancy necesita de la sesión (cerrar sesión en `/invite`, saber si hay sesión) llega como puerto `SessionPort` implementado en `app/`/`shared/di` con los casos de uso de identity. Cambiar de empresa: `switch-tenant` → `queryClient.clear()` → recarga de la ruta.
- **403 `no_active_tenant`** a mitad de uso: `app/query-client.ts` lo trata como el 401 (limpia caché y navega a `/`, cuya guardia vuelve a elegir).
- **Token de invitación:** `/invite` lo lee con `validateSearch`, lo guarda en `sessionStorage` (`omni.invite_token`) y limpia la URL; tras el login vuelve a `/invite` y lo usa; se borra al aceptar o al dar `invalid_token`.

## 8. Concurrencia y riesgos

| Riesgo | Mitigación | Test |
|---|---|---|
| Empresa sin admin por cambios simultáneos | `LockTenant FOR UPDATE` + recuento en la tx | Concurrencia (T11): 2 degradaciones, degradar + salir |
| Doble aceptación | `ConsumeInvitation` con `WHERE … IS NULL … RETURNING` | 10 aceptaciones simultáneas (T11) |
| Invitaciones duplicadas | Índice único parcial | 10 invitaciones simultáneas (T11) |
| Doble `/setup` | `CompleteSetup` condicional en la tx | 5 simultáneos (T11) |
| Ajustes pisados | `version` | Integración (T7) |
| Política por persona demasiado abierta | Solo `FOR SELECT`, lista explícita en el test de esquema | T2 + aislamiento (T11) |
| Token con empresa cambiada | Búsqueda del hash completo bajo RLS de esa empresa | Aislamiento (T11) |
| Coste por petición (membresía) | Una consulta por PK `(tenant_id, user_id)` en una tx corta | Revisión; carga en la 0016 |
| Red dentro de tx | Worker: tx del token, commit, SMTP fuera | Revisión + test con `Sender` que falla (T8) |
| Membresía y sesión en dos tx (middleware) | Limpiar la sesión es solo higiene: sin membresía no hay acceso aunque la limpieza falle | Integración (T6) |
| PII en logs | `securityLog` + test que busca emails | T8 |

## 9. Plan de tests

Unitarios por tarea; integración con Testcontainers (PostgreSQL, Valkey, Mailpit) en `make test-int`; concurrencia con `/concurrency-test` y aislamiento A/B en T11; frontend con Vitest + MSW por tarea; E2E Playwright en T15 (`/setup` → invitar → crear cuenta desde la invitación → quitar). El E2E de la 0003 sigue en verde: el usuario de desarrollo entra en "Empresa demo".

## 10. Revisión de arquitectura

Subagente `architect` (2026-12-07): **OK con cambios**, sin ADR nueva. Incorporado arriba y en las tareas:
- Bloqueantes: `tx.ForUser` lee el usuario del `Principal` (ADR-0037), no de un parámetro; `/setup` usa `CreateUserTx` y nunca reclama una cuenta existente (como dice la spec).
- Recomendables: `EnsureDevUser` devuelve el id; rol `cli` para `omni tenant create` con búsqueda del usuario en la misma tx; re-lectura del rol del actor tras `LockTenant`; `Principal` sin empresa tras limpiar una caducada; `httpx.ClientIP` para límites por IP; slot + puerto en el frontend para evitar ciclos identity↔tenancy; T6 y T8 divididos; `no-store` para las rutas nuevas; `MarkSetupDone` con `WHERE`.
- Menores: `active-tenant` valida con `ForUser` antes de abrir `WithTenant`; invitación duplicada con `ON CONFLICT DO NOTHING`; reenviar no vacía el hash; worker cancela si la empresa del `ctx` no coincide con la de los args; middleware de empresa después de CSRF; el test de esquema sigue exigiendo la política de empresa en `memberships`; `sessions.active_tenant_id` es de identity.

## 11. Análisis (`/analyze`, 2026-12-07)

Cobertura: los 17 criterios de spec §12 tienen tarea y test. Sin tareas huérfanas ni dependencias circulares. Reglas de `CLAUDE.md`: empresa de la sesión (con las dos excepciones validadas de ADR-0037), idempotencia, `InsertTx`, sin red en transacciones, límites de módulo y logs sin PII cubiertas. Hallazgos MEDIO corregidos (403 `forbidden` para no admins, cambio de rol en la siguiente petición y "quitar no borra al usuario" ya figuran en T8/T9) y uno BAJO (spec §5: `/setup` no fija empresa activa). Ningún CRÍTICO ni ALTO. **Listo para implementar: sí.**
