# ADR-0023 · Frontend hexagonal por features, fluido y ligero

**Estado:** Accepted (Diego, 2026-12-05); la estructura de carpetas queda reemplazada por [ADR-0036](0036-frontend-hexagonal-modules.md) (2026-12-06), el resto sigue vigente · **Fecha:** 2026-11-23

## Contexto
El panel lo usan agentes durante horas, con muchas conversaciones abiertas. Diego quiere el frontend con la misma limpieza que el backend (puertos y adaptadores), que se sienta fluido (transiciones suaves entre vistas) y que **no consuma mucha RAM ni CPU** en el ordenador del agente.

## Decisión
**Estructura hexagonal por features** (`web/apps/dashboard/src/features/<feature>/`, detalle en `web/CLAUDE.md`):
- `model/` = dominio (lógica pura, sin React ni fetch).
- `api/` y `realtime/` = adaptadores (único sitio que habla con el backend, mediante el cliente generado por Orval y el cliente WS).
- `containers/` + hooks = casos de uso; `ui/` = presentación (solo props).
- `index.ts` = API pública de la feature. Límites verificados en CI con `noRestrictedImports` de Biome (ADR-0035; antes `eslint-plugin-boundaries`).

**Fluidez sin peso:**
- **View Transitions API** del navegador para las navegaciones, activada con `defaultViewTransition` de TanStack Router (se ignora en navegadores sin soporte). Animaciones solo con CSS (`transform`/`opacity`); **sin librerías de animación**.
- Respetar `prefers-reduced-motion`.

**Presupuesto de recursos:**
- Listas y timeline **virtualizados** (TanStack Virtual) y paginados por cursor: el DOM solo contiene lo visible.
- Caché de TanStack Query con `gcTime` acotado y límite de conversaciones en memoria; los eventos WS parchean la caché, no recargan listas.
- Code splitting por ruta (lazy routes); dependencias nuevas pesadas requieren justificación en el PR.
- Objetivos orientativos a medir en E2E/CI: bundle inicial < 250 KB gzip (300 KB desde la ADR-0048); heap de la pestaña < 200 MB tras 1 h con 50 conversaciones abiertas; interacción < 100 ms (INP).

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Organización por tipo (components/, hooks/, services/) | Familiar | Acopla todo con todo; no escala |
| Librería de animación (p. ej. Framer Motion) | Animaciones ricas | Más JS y CPU en cada render |
| **Features hexagonales + View Transitions nativas (elegida)** | Límites claros, animación gratis para el hilo JS | Soporte desigual entre navegadores (degrada a navegación sin animación) |

## Consecuencias
- Positivas: features independientes y testeables; fluidez con coste casi nulo.
- Negativas: algo más de estructura por feature.
- Riesgo: fugas de memoria en sesiones largas. Mitigación: test E2E de sesión larga que mide el heap.

## Cómo se verifica
Reglas de límites de Biome (ADR-0035) en CI; presupuesto de bundle en CI; test E2E de memoria en sesión larga; revisión del subagente `architect`.
