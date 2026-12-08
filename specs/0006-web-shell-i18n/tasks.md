# Tareas 0006 · Shell, componentes base, tema e idiomas

Spec: [spec.md](spec.md) · Plan: [plan.md](plan.md)

Todas van en la misma rama y PR. El código que genera la CLI de shadcn puede superar las 400 líneas; el límite cuenta para el escrito a mano. Los E2E quedan en rojo desde T5 y vuelven a verde en T10.

## T1 · La cuenta creada por invitación usa el idioma que se está viendo  [estado: done]
- Módulo dueño: tenancy
- Depende de: —
- Archivos probables: `internal/modules/tenancy/{domain/tenant.go,domain/domain_test.go,app/accept.go,adapters/http/handler.go,accept_integration_test.go}`, `contracts/openapi/paths/tenancy.yaml`, generados, `specs/0004-tenancy-memberships/spec.md`
- Criterios de aceptación: `accept-new` con `Accept-Language` `en` crea la cuenta en `en`; `es` → `es`; ausente o `fr` → idioma de la empresa; reclamar una cuenta sin confirmar no cambia su idioma. Test que falla antes del cambio.
- Tests a ejecutar: `make check`, `go test -tags=integration ./internal/modules/tenancy/... ./tests/isolation/...`
- ¿Cambia contrato / migración / ADR?: contrato (solo descripción)
- Paralelizable con: T2, T3

## T2 · `@omni/ui`: tokens, Tailwind y componentes de formulario  [estado: done]
- Módulo dueño: web
- Depende de: —
- Archivos probables: `web/packages/ui/**`, `web/apps/dashboard/{components.json,package.json,vite.config.ts,scripts/check-bundle.mjs,src/main.tsx,src/test/{setup.ts,architecture.test.ts}}`, `web/biome.json`, `Makefile`, `.github/workflows/ci.yml`, `web/pnpm-lock.yaml`
- Criterios de aceptación: Button, Input, Label, Field, Select, Card y Alert de shadcn (radix) con las variables de `tokens.md`; la app carga el CSS; `make check` falla si la carga inicial supera 250 KB gzip (probado bajando el límite) y si la app importa Radix.
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no (ADR-0038 ya aceptada)
- Paralelizable con: T1, T3

## T3 · Infraestructura de idiomas  [estado: todo]
- Módulo dueño: web
- Depende de: —
- Archivos probables: `web/apps/dashboard/src/shared/{i18n/**,preferences/{storage,locale}.ts}`, `src/main.tsx`, `src/test/{setup.ts,render-app.tsx,architecture.test.ts}`, `web/packages/api-client/custom-fetch.ts`, `index.html`
- Criterios de aceptación: `resolveLocale` (dispositivo → navegador → `es`); una clave mal escrita o ausente en `en` no compila; test de paridad; `<html lang>` sigue al idioma; las peticiones llevan `Accept-Language`; formateo de fechas con zona inválida → UTC. Verificados los tipos con TypeScript 7. Con `localStorage` bloqueado o un valor desconocido, la app funciona con el de por defecto; solo se escriben las tres claves del plan §5. Los tests arrancan en `es` y no se contaminan entre sí. Hacer commit de `custom-fetch.ts` antes de `make check`.
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1, T2

## T4 · Tema, selectores, idioma de la cuenta y layout público  [estado: todo]
- Módulo dueño: web (identity)
- Depende de: T2, T3
- Archivos probables: `public/theme-init.js`, `index.html`, `src/shared/preferences/theme.ts`, `src/app/{connect-locale.ts,layout/public-layout.tsx,routes/index.ts}`, `src/modules/identity/{index.ts,presentation/{components/{locale-switcher,theme-switcher}.tsx,pages/{locale-switcher-slot,login-page,reset-password-page,verify-email-page}.tsx,hooks/mutations/use-change-locale.ts,routes.ts}}`, `src/modules/tenancy/presentation/{routes.ts,pages/invite-page.tsx}`, `@omni/ui` (DropdownMenu), tests que ahora piden `/me`
- Criterios de aceptación: tema claro/oscuro/sistema sin destello y que sigue al sistema; pantallas de acceso en el layout centrado con ambos selectores; con sesión manda `users.locale`, que queda recordado; un cambio que falla se revierte y avisa; dos cambios seguidos con respuestas desordenadas terminan en el último; sin sesión no hay `PATCH`; con sesión en una pantalla pública sí. Casos de plan §4 probados (sin conexión, `GET /me` tardío, logout en vuelo). El idioma sin sesión y el tema se sincronizan entre pestañas. `/welcome` en el layout centrado, no en el del shell (hasta T7, `AuthenticatedLayout` sigue haciendo de layout del shell).
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1

## T5 · Pantallas de acceso de identity  [estado: todo]
- Módulo dueño: web (identity)
- Depende de: T4
- Archivos probables: `src/modules/identity/presentation/{pages,components,view-models,hooks/forms}` de login, signup, verify-email, forgot y reset; `pages/profile-page.tsx` y `hooks/forms/use-profile-forms.ts` (consumen los mismos view-models); `locales/*/identity.ts`; sus tests
- Criterios de aceptación: rediseñadas con `@omni/ui`; errores y validaciones por clave; cambiar de idioma en `/login` conserva lo escrito; el registro en inglés envía `Accept-Language: en`; título de pestaña traducido; un recorrido de Vitest completo en `en`.
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1, T6

## T6 · Pantallas de acceso de tenancy  [estado: todo]
- Módulo dueño: web (tenancy)
- Depende de: T4
- Archivos probables: `src/modules/tenancy/presentation/{pages/{invite,setup,welcome}-page.tsx,components/{invitation-card,setup-form,create-tenant-form}.tsx,view-models/messages.ts}`, todos los consumidores de `errorMessage`, `fieldErrors` y `ROLE_LABELS` (miembros, empresa, selector), `locales/*/tenancy.ts`, `join-pages.test.tsx`, `settings-pages.test.tsx`
- Criterios de aceptación: rediseñadas y traducidas; `errorMessage` y `fieldErrors` devuelven claves; `/welcome` con cerrar sesión.
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1, T5

## T7 · Shell, selector de empresa y bandeja vacía  [estado: todo]
- Módulo dueño: web
- Depende de: T5, T6
- Archivos probables: `me-page.test.tsx` (se traslada), `login-flow.test.tsx`, `tenant-guard.test.tsx`, `join-pages.test.tsx` (esperan el saludo o el `select` actuales), `@omni/ui` (Sidebar, Sheet, Tooltip, Skeleton, Avatar, Empty, `app-columns`), `src/app/{layout/{app-shell,not-found,route-error}.tsx,routes/index.ts,router.ts}`, `src/modules/conversations/**`, `src/modules/identity/**` (user-menu; se borran me-page, me-card, me-state, authenticated-layout), `src/modules/tenancy/presentation/{components/tenant-switcher.tsx,pages/tenant-switcher-slot.tsx}`, `locales/*/{common,conversations}.ts`
- Criterios de aceptación: spec §9 "Shell": plegado recordado en `localStorage` sin cookie ni `Ctrl/Cmd+B`; una empresa → sin desplegable; cajón en menos de 768 px que cerrado no recibe foco; `aria-current`; saltar al contenido; sin empresa no hay entradas de empresa; ruta desconocida y fallo de carga traducidos; tras cambiar de empresa no queda ningún dato de la anterior; el menú plegado se sincroniza entre pestañas y estrechar la ventana no cambia la preferencia; con `prefers-reduced-motion` no hay animaciones.
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T1

## T8 · Perfil  [estado: todo]
- Módulo dueño: web (identity)
- Depende de: T7
- Archivos probables: `src/modules/identity/presentation/{pages/profile-page.tsx,components/{profile-form,change-password-form,sessions-list}.tsx,view-models/profile.ts}`, `locales/*/identity.ts`, `profile-page.test.tsx`
- Criterios de aceptación: rediseñado y traducido; guardar el perfil envía solo lo modificado y no revierte un idioma cambiado desde el menú, tampoco con un guardado en vuelo; fechas de sesiones en el idioma y zona de la persona.
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T9

## T9 · Ajustes de empresa y miembros  [estado: todo]
- Módulo dueño: web (tenancy)
- Depende de: T7
- Archivos probables: `src/modules/tenancy/presentation/{pages/{general-settings,members}-page.tsx,components/{general-settings-form,members-list,invitations-section}.tsx}`, `@omni/ui` (Table, Badge, AlertDialog, `page-header`), `locales/*/tenancy.ts`, `settings-pages.test.tsx`
- Criterios de aceptación: rediseñados y traducidos; las confirmaciones existentes (quitar miembro, salir de la empresa) en diálogo accesible; tablas sin desplazamiento horizontal de la página a 375 px; mismas reglas por rol que hoy.
- Tests a ejecutar: `make check`
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: T8

## T10 · Texto fuera de i18n, E2E, accesibilidad y docs  [estado: todo]
- Módulo dueño: web
- Depende de: T1, T8, T9
- Archivos probables: `src/test/hardcoded-text.test.ts`, `web/apps/dashboard/{e2e/**,playwright.config.ts,package.json}`, `web/CLAUDE.md`, `docs/design/tokens.md`, `specs/0006-web-shell-i18n/spec.md`
- Criterios de aceptación: el test falla ante un texto literal (autocomprobado); E2E de 0003/0004 adaptados; nuevos: login en inglés → español → recarga, registro en inglés que deja cuenta y correo en inglés, idioma cambiado que se mantiene en otro navegador, tema oscuro que persiste, 375 px sin desplazamiento horizontal, recorrido solo con teclado (spec §12); axe sin infracciones graves o críticas en login, bandeja, perfil y miembros en los dos temas; `web/CLAUDE.md` explica cómo añadir textos y componentes; spec marcada Implemented con los criterios comprobados.
- Tests a ejecutar: `make check`, `make e2e` (con `make dev`)
- ¿Cambia contrato / migración / ADR?: no
- Paralelizable con: —

## Orden
`T1` en cualquier momento. `T2` y `T3` → `T4` → `T5` y `T6` → `T7` → `T8` y `T9` → `T10`. `T5` y `T6` pueden ir a la vez; `T7` comparte tests con ambas.
Archivos que tocan varias tareas (ir en serie o rebasar): `app/routes/index.ts`, `identity/presentation/routes.ts`, `locales/*`, `packages/ui/package.json`, `web/pnpm-lock.yaml`, `architecture.test.ts`.
