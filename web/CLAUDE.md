# Frontend (web/)

Workspace pnpm: `apps/dashboard` (SPA agentes/admin), `apps/widget` (chat embebible, ligero), `packages/ui` (design system), `packages/api-client` (GENERADO por Orval, no editar), `packages/realtime-client`, `packages/config`.

## Comandos (desde `web/`)
`pnpm dev` · `pnpm gen` · `pnpm lint` · `pnpm typecheck` · `pnpm test` · `pnpm e2e`

## Estructura de una feature (`apps/dashboard/src/features/<feature>/`)
- `index.ts` API pública. Otras features y `routes/` solo importan de aquí.
- `api/` hooks TanStack Query sobre el cliente generado. Único sitio que habla con el backend.
- `model/` tipos y lógica pura (sin React, sin fetch). Tests unitarios aquí.
- `realtime/` handlers de eventos WS que parchean la caché de Query (`setQueryData`).
- `ui/` componentes de presentación (solo props). `containers/` conectan api + model + ui.
- `store.ts` Zustand solo para estado de UI compartido. Nunca copiar entidades del servidor.
Los límites los comprueba Biome (`noRestrictedImports` con `overrides` por carpeta en `biome.json`, ADR-0035, spec 0002): otras features y `routes/` solo importan `features/<x>` (su `index.ts`); `ui/` no importa `api/`, `containers/` ni `@omni/api-client`. Si el lint falla por un import, cambia el diseño, no la regla.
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
