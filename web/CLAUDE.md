# Frontend (web/)

Workspace pnpm: `apps/dashboard` (SPA agentes/admin), `apps/widget` (chat embebible, ligero), `packages/ui` (design system), `packages/api-client` (GENERADO por Orval, no editar; única excepción escrita a mano: `custom-fetch.ts`, que añade `credentials` y `X-CSRF-Token` a todas las peticiones), `packages/realtime-client`, `packages/config`.

## Comandos (desde `web/`)
`pnpm dev` · `pnpm gen` · `pnpm lint` · `pnpm typecheck` · `pnpm test` · `pnpm e2e`

## Estructura de un módulo (`apps/dashboard/src/modules/<módulo>/`, ADR-0036)
Mismos nombres que los módulos Go (`identity`, `conversations`…). Referencia: `modules/identity`.
- `domain/` tipos y reglas puras (sin React, sin fetch, sin `@tanstack`, sin `@omni`).
- `application/use-cases/` casos de uso como fábricas `createX(port)`. Tests con puertos falsos.
- `ports/` interfaces que los casos de uso necesitan (p. ej. `IdentityApiPort`).
- `adapters/` implementan los puertos. Único sitio que usa `@omni/api-client` (solo funciones `fetch` generadas por Orval); traducen la respuesta a tipos de dominio.
- `presentation/routes.ts` árbol de rutas del módulo (rutas por código, `lazyRouteComponent` por página). Un `loader`/`beforeLoad` solo usa una fábrica de `queryOptions` o un caso de uso de `context.container`.
- `presentation/pages/` conectan hooks y componentes. `presentation/components/` solo props.
- `presentation/hooks/queries|mutations|forms/` TanStack Query y formularios; llaman a casos de uso con `useContainer()`. Exporta la fábrica `xxxQueryOptions(container)` junto al hook.
- `presentation/view-models/` estado de vista puro (sin React), con tests unitarios.
- `presentation/realtime/` handlers WS que parchean la caché de Query. `presentation/store/` Zustand solo para UI efímera; nunca entidades del servidor.
- `index.ts` API pública. `app/`, `shared/` y otros módulos importan solo `@/modules/<m>`.

Fuera de los módulos: `app/` (router, `RouterContext { container, queryClient }`, `app/routes/index.ts` compone las rutas de cada módulo) y `shared/` (`di/container.ts` = composition root manual, el único que importa adaptadores y casos de uso; `di/container-context.tsx`; `http/`). Alias `@/` = `src/`; dentro del módulo, imports relativos. Archivos en kebab-case.
Los límites los comprueba `src/test/architecture.test.ts` (en `pnpm test` y `make check`). Si falla por un import, cambia el diseño, no la regla.
Lint y formato: Biome (`pnpm lint`, `pnpm format`), no ESLint ni Prettier. Tipos: TypeScript 7 (`pnpm typecheck`).

## Reglas
- Server state = TanStack Query. Filtros/paginación = search params de TanStack Router. UI efímera = useState/Zustand.
- Formularios con React Hook Form + Zod. Mismo esquema para validar respuestas de red cuando haga falta.
- Componentes base solo de `packages/ui` (shadcn). No dupliques primitivas en features.
- Envío de mensajes: genera `client_message_id` al componer, optimistic update, reconcilia con el evento WS.
- Timeline y lista de conversaciones virtualizados (TanStack Virtual), paginación por cursor.
- Contenido de clientes es hostil: nunca `dangerouslySetInnerHTML`; emails HTML en `<iframe sandbox>` tras sanitizar.
- Todo texto visible pasa por i18n (es, en). Accesible por teclado; atajos registrados en `command-palette`.
- La autorización real está en el backend; las guardas de ruta solo son UX.
- Tests: Vitest + Testing Library con MSW (mocks generados por Orval). E2E Playwright para journeys críticos.
- Fluidez y recursos (ADR-0023): navegaciones con View Transitions (`defaultViewTransition` de TanStack Router), animaciones solo CSS (`transform`/`opacity`), sin librerías de animación, respeta `prefers-reduced-motion`. Rutas con lazy loading; caché de Query con `gcTime` acotado; nada de dependencias pesadas sin justificarlo en el PR.
