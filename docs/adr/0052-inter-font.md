# ADR-0052 · Letra Inter en el panel

**Estado:** Accepted · **Fecha:** 2027-01-02

## Contexto
El rediseño de Diego (artefacto «Omni: rediseño de la interfaz», spec 0086) usa Inter. El panel usa Geist desde la
ADR-0048, servida por nosotros.

## Decisión
El panel usa Inter variable (OFL-1.1) desde `@fontsource-variable/inter`, servida por la propia app con
`font-display: swap`, igual que Geist. Reemplaza el punto 3 de la ADR-0048; el resto de esa ADR sigue vigente.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Seguir con Geist | Sin cambio | No es la letra del diseño |
| Inter desde Google Fonts | Sin paquete | Pedido a otro dominio en cada carga |
| Inter variable propia (elegida) | Letra del diseño, sin terceros | Un paquete de fuentes más |

## Consecuencias
Positivas: la letra del diseño, números tabulares. Negativas: un paquete de fuentes (no cuenta en el presupuesto de
JavaScript). Riesgo: cambio de ancho del texto; las pantallas se revisan en cada parte del rediseño.

## Cómo se verifica
`web/apps/dashboard/src/main.tsx` importa la hoja de Inter; `styles.css` declara `"Inter Variable"` primero.

## Referencias
ADR-0048, spec 0086.
