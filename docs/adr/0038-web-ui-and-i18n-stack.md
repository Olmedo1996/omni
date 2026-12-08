# ADR-0038 · Tailwind + shadcn/ui (Radix) e i18next para la interfaz

**Estado:** Accepted (Diego, 2026-12-08) · **Fecha:** 2026-12-08

## Contexto
El dashboard no tiene hojas de estilo, componentes base ni traducciones: los textos están en español dentro del código (specs 0003 y 0004). La spec 0006 necesita las tres cosas, y todas las pantallas posteriores se construirán encima. `UX_PRINCIPLES.md` §4 y `TECH_STACK.md` ya nombran Tailwind y shadcn/ui; faltaba decidirlo en una ADR y elegir la librería de idiomas. ADR-0023 exige poco peso y ninguna librería de animación.

## Decisión
- **Tailwind CSS v4**, con los colores, radios y tipografía como variables CSS (`docs/design/tokens.md`).
- **shadcn/ui sobre Radix** (`--base radix`; no Base UI) como único origen de componentes base. El código generado vive en `web/packages/ui` y es nuestro: se edita, se revisa y se traduce. Iconos: `lucide-react`.
- Los componentes se añaden con la CLI de shadcn (versión fijada); su MCP está en `.mcp.json` para consultar el registro. Solo el registro oficial `@shadcn`: un registro de terceros requiere aprobación.
- **i18next + react-i18next** para las traducciones, con `es` y `en`, claves comprobadas por TypeScript y fechas y números con `Intl`.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Biblioteca de componentes empaquetada (MUI, Mantine) | Mucho hecho | Más peso, estilo difícil de cambiar, otra forma de tematizar |
| CSS propio + Radix a mano | Menos dependencias | Rehacer lo que shadcn ya resuelve, incluida la accesibilidad |
| shadcn sobre Base UI | Es el valor por defecto actual de la CLI | `UX_PRINCIPLES.md` pide Radix; cambiar no aporta nada hoy |
| Diccionario propio tipado | Cero dependencias | Habría que escribir plurales, interpolación y carga por idioma |
| Lingui o Paraglide | Mensajes compilados, menos peso | Paso de compilación y herramientas extra; menos extendido |
| **Tailwind + shadcn/Radix + i18next (elegida)** | Componentes accesibles y propios; librería de idiomas estándar | Varias dependencias nuevas; el código de shadcn lo mantenemos nosotros |

## Consecuencias
- Positivas: una sola forma de dar estilo; claro y oscuro salen de las mismas variables; las traducciones que falten se detectan antes de fusionar.
- Negativas: actualizar un componente de shadcn es manual; el bundle crece (Radix, i18next).
- Riesgos: superar el presupuesto de 250 KB (mitigación: comprobación en CI, spec 0006). Textos en inglés dentro del código de shadcn, como el título oculto del menú móvil (mitigación: pasan por i18n). Compatibilidad de los tipos de i18next con TypeScript 7 (a verificar en la primera tarea de i18n).

## Cómo se verifica
`make check`: paridad de claves `es`/`en`, ningún texto visible fuera de i18n y presupuesto de bundle. Test de arquitectura: `apps/` no importa Radix directamente, solo `@omni/ui`.

## Referencias
[shadcn/ui monorepo](https://ui.shadcn.com/docs/monorepo) · [shadcn MCP](https://ui.shadcn.com/docs/mcp) · ADR-0023 · ADR-0036 · spec 0006.
