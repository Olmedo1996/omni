# ADR-0044 · Preact para el widget de chat web

**Estado:** Accepted (Diego aprobó las recomendaciones de la spec 0028, 2026-12-17) · **Fecha:** 2026-12-17

## Contexto
El widget de chat web (spec 0028) se carga en sitios de terceros: cada visitante descarga el cargador `sdk.js` y, al abrir el chat, la app que vive en el iframe. El tamaño se paga en cada página del cliente, no solo en el panel. El panel usa React, Radix y TanStack, que juntos pasan de 100 KB gzip. Chatwoot usa Vue con un paquete del widget mucho más grande que el cargador, y su cargador comparte el código de la página. CLAUDE.md pide una ADR para dependencias nuevas.

## Decisión
- La app del widget (`web/apps/widget`) usa Preact 11 con CSS propio, sin Radix, TanStack ni Tailwind. Se escribe con JSX igual que el panel.
- Dos salidas de Vite: `frame.html` con sus assets (la app del iframe, servida en `/widget/`) y `sdk.js` como IIFE sin dependencias (el cargador que pega el sitio).
- Presupuestos: app ≤ 60 KB gzip y cargador ≤ 5 KB gzip, comprobados por `pnpm --filter @omni/widget check:bundle` en `make check`. Hoy: app 15,1 KB y cargador 2,6 KB.
- El cargador dibuja la burbuja en un shadow root cerrado y no toca nada más de la página. La app y el cargador hablan solo por `postMessage` con el protocolo versionado `v: 1` (`src/shared/protocol.ts`): cada lado comprueba el origen y la ventana de origen y descarta lo que no reconoce.
- El paquete lleva licencia MIT (ADR-0027), aparte de la AGPL del resto.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Preact con CSS propio | Unos 4 KB de base; misma forma de escribir componentes que el panel | Otra librería en el repo; algunos paquetes de React no sirven sin compat |
| React como el panel | Una sola librería | Unos 45 KB gzip de base antes de escribir nada; el presupuesto de 60 KB queda casi gastado |
| Web components sin librería | Nada que descargar | Estado y renderizado a mano; más código propio que mantener y probar |
| Vue como Chatwoot | Referencia directa | Tercera forma de escribir componentes en el repo; más pesado que Preact |

## Consecuencias
Positivas: el widget pesa una fracción del presupuesto y deja margen para adjuntos y más idiomas. El panel no cambia.
Negativas: los componentes del panel (`@omni/ui`) no se reutilizan en el widget; los estilos del widget se mantienen aparte.
Riesgos: si el widget crece hasta necesitar componentes complejos, el presupuesto avisa antes de fusionar; subirlo requiere actualizar esta ADR.

## Cómo se verifica
`check:bundle` falla si la app pasa de 60 KB o el cargador de 5 KB. Las pruebas de `web/apps/widget` cubren el protocolo (origen y versión), el cargador (sesión, token por sitio, cola de llamadas) y la app (inicio, envío, reintento, email).

## Referencias
`specs/0028-web-widget/spec.md` (pregunta 3), `docs/research/chatwoot-web-widget.md`, ADR-0023 (presupuesto del panel), ADR-0027 (licencias).
