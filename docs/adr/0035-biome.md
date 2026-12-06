# ADR-0035 · Biome como linter y formateador del frontend

**Estado:** Accepted (Diego, 2026-12-06) · **Fecha:** 2026-12-06

## Contexto
El walking skeleton (spec 0001) empezó con ESLint + typescript-eslint. Al implementarlo apareció un límite real: typescript-eslint solo admite TypeScript `< 6.1`, así que obligaba a quedarse en TypeScript 6 cuando TypeScript 7 (compilador nativo, mucho más rápido) ya es estable. Diego pidió usar Biome por ser un proyecto nuevo, con menos dependencias y actualizaciones recientes que reducen superficie de vulnerabilidades.

## Decisión
**Biome** (`@biomejs/biome`, configuración en `web/biome.json`) es el único linter y formateador de `web/`: `pnpm lint` = `biome check .` y `pnpm format` = `biome check --write .`. Se elimina ESLint. El tipado lo comprueba `tsc --noEmit` con **TypeScript 7**.

> Desde [ADR-0036](0036-frontend-hexagonal-modules.md) (2026-12-06) los límites entre módulos y capas los comprueba un test de arquitectura (`src/test/architecture.test.ts`), no `noRestrictedImports`: los `overrides` de Biome se sustituyen entre sí. Biome sigue para lint y formato.

Los límites entre features (ADR-0023) se comprueban con la regla `noRestrictedImports` de Biome mediante `overrides` por carpeta en `web/biome.json` (`ui/` no puede importar `api/`, `containers/` ni `@omni/api-client`; nadie importa el interior de otra feature, solo su `index.ts`). Configurado en la spec 0002 (adelantado desde la 0006 por decisión de Diego, 2026-12-06). Los `patterns` admiten globs estilo gitignore; `*` también casa con `..`, por eso la regla reautoriza subir dentro de la propia feature (`!../../model/**`).

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| ESLint + typescript-eslint + eslint-plugin-boundaries | Ecosistema enorme; `boundaries` hecho a medida | Decenas de dependencias; ata la versión de TypeScript; lento |
| Oxlint + Prettier | Muy rápido | Dos herramientas; reglas de tipos y plugins aún inmaduros |
| **Biome (elegida)** | Un binario sin dependencias para lint + formato + orden de imports; rápido; no depende de la versión de TypeScript; reglas de React hooks y `noDangerouslySetInnerHtml` incluidas | Menos plugins; los límites de features se expresan con `noRestrictedImports` en vez de un plugin dedicado |

## Consecuencias
- Positivas: TypeScript 7 desde ya; `node_modules` más pequeño; un solo comando formatea y ordena imports.
- Negativas: `eslint-plugin-boundaries` no existe en Biome; las reglas de límites son patrones de importación por carpeta (menos expresivas).
- Riesgo: una regla que solo exista en ESLint. Mitigación: si hace falta, Biome admite plugins GritQL; si no alcanza, se reabre esta ADR.

## Cómo se verifica
Job `frontend` del CI: `pnpm -C web lint` (Biome) y `pnpm -C web typecheck` (TypeScript 7). Desde la spec 0002, un import que cruce límites hace fallar `biome check`.

## Referencias
[Biome](https://biomejs.dev/) · [noRestrictedImports](https://biomejs.dev/linter/rules/no-restricted-imports/) · ADR-0023 · spec 0001 (plan §1, desviaciones).
