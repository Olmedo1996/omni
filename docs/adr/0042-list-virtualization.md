# ADR-0042 · Virtualización de listas con `@tanstack/react-virtual`

**Estado:** Accepted (decisión de Claude por encargo de Diego, 2026-12-13; revisable) · **Fecha:** 2026-12-13

## Contexto
`UX_PRINCIPLES.md` §3 exige listas y timeline virtualizados (abrir una conversación < 300 ms). La bandeja (spec 0015) crecía sin límite en el DOM: cada "Cargar más" añade 30 filas y cada "mensajes anteriores" 50 burbujas. CLAUDE.md exige una ADR para dependencias nuevas.

## Decisión
Usar `@tanstack/react-virtual` (3.x, sin dependencias propias, mismo ecosistema que Router y Query ya usados) para la lista de conversaciones y el hilo. Solo en `modules/conversations`; ningún otro módulo la importa.

## Alternativas
| Opción | Pros | Contras |
|---|---|---|
| `react-window` | Pequeña | Alturas variables incómodas (el hilo las tiene) |
| `react-virtuoso` | Hilos con scroll al final incluidos | Más grande, API propia |
| Sin virtualizar | Sin dependencia | DOM crece sin límite; incumple UX §3 |

## Consecuencias
Positivas: DOM acotado (≈ lo visible + margen). Negativas: jsdom no tiene layout, así que los tests dependen de `overscan` y del tamaño inicial; la altura de las burbujas se mide en el navegador (`measureElement`). Riesgo: accesibilidad del scroll → se mantienen `role="log"`/lista y los elementos fuera de pantalla no están en el DOM (los lectores de pantalla leen lo renderizado); el hilo sigue anunciando mensajes nuevos con `aria-live`.

## Cómo se verifica
Tests de la bandeja (filas y mensajes visibles), `pnpm check:bundle` (tamaño) y revisión manual del scroll.

## Referencias
`docs/design/UX_PRINCIPLES.md` §3, `specs/0015-agent-inbox-ui/spec.md`.
