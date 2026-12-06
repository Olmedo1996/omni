# ADR-0036 · Frontend hexagonal por módulos con puertos, casos de uso y DI manual

**Estado:** Accepted (Diego, 2026-12-06) · **Fecha:** 2026-12-06 · Reemplaza la parte de **estructura** de [ADR-0023](0023-frontend-features.md) (la fluidez y el presupuesto de recursos siguen vigentes) y la parte de **límites** de [ADR-0035](0035-biome.md).

## Contexto
ADR-0023 llamaba "hexagonal" al frontend, pero la feature `api/` envolvía directamente los hooks de React Query generados por Orval: no había **puertos** (interfaces), ni **casos de uso** separados, ni un sitio único que decidiera qué adaptador usa cada caso de uso. Diego quiere la misma arquitectura que en su proyecto `ocr-system` (`docs/09-arquitectura-frontend.md`): módulos simétricos al backend con `domain/`, `application/`, `ports/`, `adapters/` y `presentation/`, y un contenedor de dependencias manual. Solo existía la feature `me` (spec 0001), así que cambiar ahora costaba casi nada; antes de las pantallas de login de la spec 0003.

Además, las reglas de límites en Biome (`noRestrictedImports` con `overrides`) no pueden expresar "otro módulo distinto del mío", y cada `override` **sustituye** las opciones del anterior en vez de sumarlas (comprobado con Biome 2.6), así que combinar reglas de módulo, de capa y de profundidad se volvía ilegible.

## Decisión
**Estructura** (`web/apps/dashboard/src/`), detalle en `web/CLAUDE.md`:
```text
app/            router, composición de rutas de los módulos, RouterContext { container, queryClient }
modules/<m>/    mismos nombres que los módulos Go (identity, conversations…)
  domain/       tipos y reglas puras (sin React, sin fetch, sin @tanstack, sin @omni)
  application/use-cases/   casos de uso: fábricas createX(port) que orquestan domain + ports
  ports/        interfaces que los casos de uso necesitan del exterior
  adapters/     implementan los ports; único sitio que usa @omni/api-client (cliente generado)
  presentation/
    routes.ts        árbol de rutas del módulo, con carga diferida por ruta
    pages/           conectan hooks con componentes
    components/      solo props (sin hooks de datos, sin contenedor, sin React Query)
    hooks/queries|mutations|forms/   TanStack Query y formularios; llaman a casos de uso vía contenedor
    view-models/     lógica pura de estado de vista, testeable sin React
    store/           Zustand solo para UI efímera del módulo
  index.ts      API pública del módulo
shared/di/      contenedor manual (container.ts) y su contexto React (container-context.tsx)
shared/http/    errores y utilidades HTTP sin dominio
```
- **Contrato primero (ADR-0017) se mantiene:** Orval genera solo funciones `fetch` y mocks MSW (`client: 'fetch'`), ya no hooks de React Query. Los adaptadores envuelven esas funciones y traducen respuestas a tipos de dominio (`null` sin sesión, error tipado en 5xx).
- **Rutas por código dentro de cada módulo** (`presentation/routes.ts`) compuestas en `app/routes/index.ts`; sin rutas por archivos ni `routeTree.gen.ts`. Cada página se carga con `lazyRouteComponent`. Un `loader`/`beforeLoad` solo usa una fábrica de `queryOptions` de `hooks/queries/` o un caso de uso del contenedor (`context.container`).
- **Contenedor de DI manual** (`shared/di/container.ts`), sin librería: el único sitio fuera de un módulo que importa sus `adapters/` y `application/`. `createContainer(overrides)` acepta puertos falsos en tests.
- **Importaciones:** entre módulos y desde `app/`/`shared/`, solo `@/modules/<m>` (su `index.ts`). Dentro del módulo, rutas relativas. Alias `@/` = `src/`.
- **Archivos en kebab-case** (`useFilenamingConvention` de Biome).
- **Límites verificados por un test de arquitectura** (`src/test/architecture.test.ts`, corre en `pnpm test`/`make check`) en vez de `noRestrictedImports`. Biome sigue con lint y formato (ADR-0035).

| Capa | Puede importar de su módulo | Paquetes prohibidos |
|---|---|---|
| `domain/` | `domain/` | react, @tanstack/*, @omni/* |
| `application/` | `domain/`, `ports/`, `application/` | react, @tanstack/*, @omni/* |
| `ports/` | `domain/`, `ports/` | react, @tanstack/*, @omni/* |
| `adapters/` | `domain/`, `ports/`, `adapters/` | react, @tanstack/* |
| `presentation/` | `domain/`, `application/` (tipos), `presentation/` | @omni/api-client |

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Seguir con features de ADR-0023 (`api/`, `model/`, `ui/`, `containers/`) | Menos archivos | Sin puertos: cambiar o simular el backend toca la feature entera; no es la arquitectura que Diego quiere aprender |
| Copiar ocr-system literalmente (cliente HTTP escrito a mano, componentes que llaman a hooks) | Idéntico al proyecto de referencia | Pierde el contrato generado (ADR-0017) y los componentes testeables solo con props |
| **Módulos hexagonales con adaptadores sobre el cliente generado (elegida)** | Puertos reales, contrato primero, mocks MSW generados, componentes puros | Más archivos por módulo |
| Límites con `dependency-cruiser` | Reglas expresivas | Dependencia nueva que necesita la API JS de TypeScript, ausente en TypeScript 7 |
| Límites con Biome `noRestrictedImports` | Ya instalado | No expresa "otro módulo"; los `overrides` se pisan entre sí |

## Consecuencias
- Positivas: casos de uso y dominio testeables sin React ni red; el adaptador HTTP se cambia en un solo sitio; estructura simétrica al backend; reglas de límites legibles en un solo archivo con mensajes claros.
- Negativas: más archivos por módulo (coste aceptado, igual que en ocr-system); el contenedor crece con cada módulo.
- Riesgos: el contenedor importa todos los adaptadores, que van al bundle inicial. Mitigación: los adaptadores son finos; las páginas (lo pesado) se cargan por ruta. El test de arquitectura usa una expresión regular de imports: el segundo caso del test comprueba que sigue encontrando archivos e imports, para que no pase en vacío.

## Cómo se verifica
`src/test/architecture.test.ts` en `make check`; `useFilenamingConvention` en `biome check`; build con un chunk por página (`vite build`); revisión del subagente `architect`.

## Referencias
ADR-0017 · ADR-0023 · ADR-0035 · `ocr-system/docs/09-arquitectura-frontend.md` (proyecto personal de Diego).
