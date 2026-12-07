# 0004 · Tareas

Spec: [spec.md](spec.md) · Plan: [plan.md](plan.md). Cada tarea: TDD, un commit, `make check` en verde; `make test-int` si toca persistencia.

## T1 · Contrato OpenAPI de tenancy  [estado: done]
- Módulo dueño: tenancy (contrato)
- Depende de: —
- Archivos probables: `contracts/openapi/paths/tenancy.yaml`, `contracts/openapi/schemas/tenancy.yaml`, `contracts/openapi/openapi.yaml`, `contracts/openapi/responses/errors.yaml`, `internal/modules/tenancy/adapters/http/{cfg.yaml,generate.go}`, `internal/bootstrap/bootstrap.go` (`publicAuthRoutes`), `internal/bootstrap/router_test.go`
- Criterios de aceptación: endpoints, esquemas y `code` de spec §7; `make gen` genera Go (strict) y Orval (+MSW); `preview`, `accept-new` y `POST /setup` en la lista de rutas públicas de CSRF y el test que recorre el contrato lo cubre.
- Tests a ejecutar: `make check` (lint del contrato, drift de generados), `go test ./internal/bootstrap/... -run TestPublicAuthRoute`
- ¿Cambia contrato / migración / ADR?: contrato sí
- Paralelizable con: T2, T5

## T2 · Plataforma: `tx.ForUser`, excepción del test de esquema y empresa activa en el Principal  [estado: done]
- Módulo dueño: platform
- Depende de: —
- Archivos probables: `internal/platform/tx/tx.go`, `tx_test.go`, `tx_integration_test.go`, `schema_integration_test.go`, `internal/platform/auth/auth.go`, `.claude/skills/db-migration/SKILL.md` (plantilla de la política por persona)
- Criterios de aceptación: `ForUser(ctx, reason, fn)` toma el usuario de `auth.PrincipalFrom(ctx)` y fija `app.user_id` solo en la transacción; sin principal → `ErrNoPrincipal` sin tocar la BD; no se anida con `WithTenant`, registra `reason`; el test de esquema acepta solo políticas `FOR SELECT` con `app.user_id` en tablas de `userScopedTables` y falla con una `FOR ALL` por persona, sin dejar de exigir la política de empresa; `Principal.ActiveTenantID`.
- Tests a ejecutar: `go test ./internal/platform/...`, `make test-int` (tx)
- ¿Cambia contrato / migración / ADR?: no (aplica ADR-0037)
- Paralelizable con: T1, T5

## T3 · Migración y consultas sqlc  [estado: done]
- Módulo dueño: tenancy (+ consultas de sesión de identity)
- Depende de: T2
- Archivos probables: `migrations/<ts>_create_tenancy_tables.sql`, `db/queries/tenancy/{tenants,memberships,invitations,installation}.sql`, `db/queries/identity/sessions.sql`, `sqlc.yaml`, generados sqlc
- Criterios de aceptación: esquema exacto de spec §8 y plan §4; RLS forzada en `memberships` e `invitations`; política `memberships_read_own`; fila de `installation`; `sessions.active_tenant_id`; `TestSchema_TenantTablesHaveForcedRLS` en verde; `Down` funciona.
- Tests a ejecutar: `make gen`, `make test-int` (esquema, migración arriba/abajo, consultas básicas con `ForUser`: lee solo las suyas y no puede escribir)
- ¿Cambia contrato / migración / ADR?: migración sí
- Paralelizable con: T5

## T4 · identity: API en la transacción del llamador y empresa activa  [estado: done]
- Módulo dueño: identity
- Depende de: T3
- Archivos probables: `internal/modules/identity/identity.go`, `app/{tenancy_support.go,ports.go,service.go}`, `adapters/postgres/repo.go`, tests
- Criterios de aceptación: `PreparePassword`, `CreateUserTx` (existente → `ErrAccountExists`), `CreateOrClaimUserTx` (nuevo / sin confirmar reclamado con sesiones revocadas / confirmado → `ErrAccountExists`), `AccountState`, `UsersByIDsTx`, `UserIDByEmailTx`, `SetActiveTenantTx`, `ClearActiveTenantTx`; ninguna abre su propia tx salvo `AccountState`; funcionan dentro de `tx.WithTenant`; `Authenticate` devuelve `ActiveTenantID`; `EnsureDevUser` devuelve el id; hash ficticio perezoso. Si el diff pasa de ~400 líneas, partir en dos commits (creación de usuarios / sesión).
- Tests a ejecutar: unitarios con fakes, `make test-int` (identity, incluido uso dentro de `WithTenant`)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T5

## T5 · tenancy: dominio  [estado: done]
- Módulo dueño: tenancy
- Depende de: —
- Archivos probables: `internal/modules/tenancy/domain/{role.go,tenant.go,invitation.go,token.go,setup.go,errors.go}` y tests; bloque depguard del módulo (`/new-module`)
- Criterios de aceptación: matriz de permisos de spec §3; validación de nombre, idioma y zona horaria; estados de invitación y caducidad de 7 días; token `base64url(tenant_id ‖ 32 bytes)` con decodificación que rechaza longitud y base64 inválidos; código de instalación estable, formateado en grupos de 4 y comparado en tiempo constante; reglas de último admin como función pura.
- Tests a ejecutar: `go test ./internal/modules/tenancy/domain/...`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1, T2, T3, T4

## T6 · tenancy: esqueleto del módulo, middleware de empresa y `Authorize`  [estado: done]
- Módulo dueño: tenancy
- Depende de: T1, T3, T4, T5
- Archivos probables: `internal/modules/tenancy/{tenancy.go,module.go}`, `app/{ports.go,security_log.go,metrics.go}`, `adapters/postgres/repo.go` (membresías), `adapters/http/handler.go` (esqueleto), `internal/bootstrap/bootstrap.go`, `internal/platform/httpx/headers.go` (`no-store` para las rutas nuevas), `internal/platform/config` (`TENANT_CREATION_ENABLED`), `.env.example`, `.golangci.yml` (depguard)
- Criterios de aceptación: middleware según plan §6, montado después de CSRF (miembro → empresa y rol en `ctx`; no miembro → se limpia la sesión, `Principal` sin empresa; BD caída → 503); `Authorize` con 403 `no_active_tenant`/`forbidden`; `no-store` en `/tenant*`, `/tenants`, `/invitations/*`, `/setup`; límites por IP con `httpx.ClientIP`.
- Tests a ejecutar: unitarios del middleware con fakes, `make test-int` (bootstrap)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T14 (frontend contra mocks)

## T7 · tenancy: mis empresas, empresa activa y crear empresa  [estado: todo]
- Módulo dueño: tenancy
- Depende de: T6
- Archivos probables: `app/{active_tenant.go,create_tenant.go}`, `adapters/postgres/repo.go`, `adapters/http/handler.go`, tests
- Criterios de aceptación: `GET /me/tenants` con `ForUser`; `POST /me/active-tenant` valida con `ForUser` antes de `WithTenant` (404 uniforme), actualiza `last_used_at`; `POST /tenants` (permiso, email confirmado, 5/día, admin + empresa activa, `MarkSetupDone`).
- Tests a ejecutar: unitarios, `make test-int` (tenancy)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## T8 · tenancy: ajustes y miembros con último admin  [estado: todo]
- Módulo dueño: tenancy
- Depende de: T7
- Archivos probables: `app/{settings.go,members.go}`, `adapters/postgres/repo.go`, `adapters/http/handler.go`, tests
- Criterios de aceptación: `GET/PATCH /tenant` con `version` (409 `version_conflict`); `GET /tenant/members`; `PATCH`/`DELETE /tenant/members/{user_id}` y `POST /tenant/leave` con `LockTenant`, re-lectura del rol del actor y recuento (409 `last_admin`); quitar vacía la empresa activa de las sesiones del quitado y **no** borra su usuario; un agent o supervisor recibe 403 `forbidden` en `PATCH /tenant` y en las acciones de miembros; un cambio de rol se nota en la siguiente petición del afectado sin cerrar su sesión; logs de seguridad.
- Tests a ejecutar: unitarios, `make test-int` (tenancy)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T9 (comparten `handler.go` y `repo.go`: en serie si es el mismo árbol)

## T9 · tenancy: gestión de invitaciones  [estado: todo]
- Módulo dueño: tenancy
- Depende de: T7
- Archivos probables: `app/invitations.go`, `adapters/postgres/repo.go`, `adapters/http/handler.go`, tests
- Criterios de aceptación: crear (409 `already_member`, `invitation_pending` con `ON CONFLICT DO NOTHING`, caducada revocada, 50/h), listar, reenviar (nueva caducidad, encola, no vacía el hash), revocar (idempotente); un agent o supervisor recibe 403 `forbidden`; el job se encola con `InsertTx` en la misma tx; sin email en logs.
- Tests a ejecutar: unitarios, `make test-int` (tenancy)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T8

## T10 · tenancy: envío del correo de invitación  [estado: todo]
- Módulo dueño: tenancy
- Depende de: T9
- Archivos probables: `app/send_invitation.go`, `adapters/jobs/send_invitation.go`, `adapters/mail/{render.go,templates/}`, `internal/bootstrap/bootstrap.go` (`Workers`), tests
- Criterios de aceptación: job único por `(tenant_id, invitation_id)`; cancela si la empresa del `ctx` no coincide con los args; si la invitación ya no está abierta, termina sin enviar; token generado y hash guardado en la tx, correo enviado después en el idioma de la empresa; reintento → solo vale el último enlace; sin email ni token en logs.
- Tests a ejecutar: unitarios (render), `make test-int` (Mailpit, `Sender` que falla)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T8, T12

## T11 · tenancy: ver y aceptar invitaciones  [estado: todo]
- Módulo dueño: tenancy
- Depende de: T4, T10
- Archivos probables: `app/accept.go`, `adapters/http/handler.go`, tests
- Criterios de aceptación: `preview` (400 `invalid_token` uniforme, `account_state`), `accept` (mismo email, membresía `ON CONFLICT DO NOTHING`, empresa activa), `accept-new` (`CreateOrClaimUserTx`: crea o reclama una cuenta sin confirmar, confirma el email; 409 `account_exists` deja la invitación abierta; funciona con `SIGNUP_ENABLED=false`); rate limit por IP.
- Tests a ejecutar: unitarios, `make test-int` (tenancy, con el token real enviado a Mailpit)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T12

## T12 · Instalación: `/setup`, código en el log, `omni tenant create` y empresa demo  [estado: todo]
- Módulo dueño: tenancy (+ `cmd/omni`, `bootstrap`, `platform/config`)
- Depende de: T7
- Archivos probables: `app/{setup.go,dev_tenant.go}`, `adapters/http/handler.go`, `internal/bootstrap/bootstrap.go`, `internal/platform/config` (rol `cli`), `cmd/omni/{main.go,main_test.go}`, `docs/guides/LOCAL_SETUP.md`
- Criterios de aceptación: `GET /setup` (`available`), `POST /setup` (403 `invalid_setup_code`, 409 `setup_done`/`account_exists` con `CreateUserTx`, todo en una tx); warn con el código solo si está pendiente; `omni tenant create --name --admin-email [--locale --time-zone]` con rol `cli` (solo `DATABASE_URL`), búsqueda del usuario en la misma tx y error claro si no existe; en desarrollo `dev@omni.local` es admin de "Empresa demo" (idempotente, usa el id que devuelve `EnsureDevUser`) y la instalación queda configurada.
- Tests a ejecutar: unitarios (CLI: argumentos y config `cli`), `make test-int` (setup, CLI, bootstrap en desarrollo)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T11

## T13 · Concurrencia y aislamiento entre empresas  [estado: todo]
- Módulo dueño: tenancy
- Depende de: T8, T10, T11, T12
- Archivos probables: `internal/modules/tenancy/{concurrency_integration_test.go,isolation_integration_test.go}`
- Criterios de aceptación: (concurrencia) 2 degradaciones simultáneas → queda 1 admin; degradar + salir → queda 1; 10 aceptaciones del mismo token → 1 membresía; 10 invitaciones al mismo email → 1; 5 `/setup` → 1 empresa. (Aislamiento) admin de A no lee ni modifica miembros, invitaciones ni ajustes de B, también con ids adivinados; `active-tenant` con empresa ajena o inexistente → mismo 404; token de B con la empresa cambiada a A → `invalid_token`; con `ForUser` no se ven membresías de otra persona.
- Tests a ejecutar: `make test-int`, `make test-race`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T15, T16

## T14 · Frontend: módulo tenancy, guardia de empresa, selector y `/welcome`  [estado: todo]
- Módulo dueño: web (tenancy)
- Depende de: T1
- Archivos probables: `web/apps/dashboard/src/modules/tenancy/{domain,ports,adapters,application,presentation}/**`, `src/modules/tenancy/index.ts`, `src/modules/identity/presentation/{routes.ts,pages/authenticated-layout.tsx}` (padre configurable para `/`, layout exportado con `headerSlot`), `src/app/routes/index.ts`, `src/app/query-client.ts`, `src/shared/di/container.ts`
- Criterios de aceptación: casos de uso con puertos falsos; adaptador traduce `code` a errores de dominio; `tenantLayout` elige la empresa más reciente o lleva a `/welcome`; `/welcome` crea empresa (o solo muestra el texto si está desactivado); `TenantSwitcher` (colocado por `app/` en el slot) cambia y vacía la caché; tenancy no importa identity ni al revés (sesión vía `SessionPort` inyectado); 403 `no_active_tenant` vuelve a elegir; test de arquitectura en verde.
- Tests a ejecutar: `pnpm --filter dashboard test`, `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T2–T13

## T15 · Frontend: ajustes generales y miembros/invitaciones  [estado: todo]
- Módulo dueño: web (tenancy)
- Depende de: T14
- Archivos probables: `src/modules/tenancy/presentation/pages/{general-settings-page,members-page}.tsx`, componentes, hooks, tests
- Criterios de aceptación: spec §9 (`/settings/general` con conflicto de versión; `/settings/members` con acciones según rol, `last_admin` explicado, confirmación antes de quitar o salir, invitar, reenviar, revocar, estados vacío/enviando).
- Tests a ejecutar: Vitest + MSW
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T16 (archivos distintos; `routes.ts` en serie)

## T16 · Frontend: `/invite` y `/setup`  [estado: todo]
- Módulo dueño: web (tenancy)
- Depende de: T14
- Archivos probables: `src/modules/tenancy/presentation/pages/{invite-page,setup-page}.tsx`, hooks, tests
- Criterios de aceptación: `/invite` guarda el token en `sessionStorage` y limpia la URL; tres variantes según `account_state` y sesión; email distinto con "cerrar sesión"; vuelta tras login; `/setup` solo con `available`, errores de código y `setup_done`, al terminar va al login.
- Tests a ejecutar: Vitest + MSW
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T15

## T17 · E2E, documentación y verificación de la spec  [estado: todo]
- Módulo dueño: tenancy (+ docs)
- Depende de: T13, T15, T16
- Archivos probables: `web/apps/dashboard/e2e/tenancy.spec.ts`, E2E existentes, `docs/DOMAIN_MODEL.md`, `docs/MULTITENANCY_SECURITY.md` §2, `docs/guides/LOCAL_SETUP.md`, `.env.example`, `specs/0004-tenancy-memberships/spec.md` (estado Implemented + tabla de verificación)
- Criterios de aceptación: E2E de spec §11 en verde (base vacía para `/setup`: proyecto Playwright propio o BD reiniciada) y los de 0001/0003 siguen en verde con la empresa demo; docs actualizados; cada criterio de spec §12 enlazado a su test.
- Tests a ejecutar: `make check`, `make test-int`, `make test-race`, `make e2e`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## Resumen
- 17 tareas. Frontera inicial: **T1, T2, T5, T14** (T14 solo necesita T1).
- Secuencia backend: T2 → T3 → T4 → T6 → T7 → {T8, T9 → T10 → T11, T12} → T13 → T17.
- Paralelizables: T5 con T1–T4; T14–T16 (frontend contra mocks) con el backend; T8 con T9/T10; T11 con T12; T15 con T16.
- Archivos que tocan varias tareas (ir en serie): `internal/modules/tenancy/adapters/http/handler.go` y `adapters/postgres/repo.go` (T6–T12), `internal/bootstrap/bootstrap.go` (T1, T6, T10, T12), `web/.../tenancy/presentation/routes.ts` y `app/routes/index.ts` (T14–T16).
