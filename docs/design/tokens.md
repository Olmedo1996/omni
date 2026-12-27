# Tokens de diseño

> Fuente única de colores, tipografía y medidas (tarea 0.10, spec 0006). El código los declara como variables CSS en `web/packages/ui`; si cambian allí, cambian aquí en el mismo PR. Estilo: sobrio y compacto, grises neutros y un solo acento índigo (`UX_PRINCIPLES.md` §4).

## 1. Color
Nombres de shadcn/ui. Valores en OKLCH. Los componentes usan siempre el nombre semántico, nunca un color literal.

| Token | Claro | Oscuro | Uso |
|---|---|---|---|
| `background` | `oklch(1 0 0)` | `oklch(0.145 0 0)` | Fondo de la página |
| `foreground` | `oklch(0.145 0 0)` | `oklch(0.985 0 0)` | Texto |
| `card`, `popover` | `oklch(1 0 0)` | `oklch(0.205 0 0)` | Tarjetas y menús |
| `muted` | `oklch(0.97 0 0)` | `oklch(0.269 0 0)` | Fondos suaves |
| `secondary` | `oklch(0.96 0.015 285)` | `oklch(0.28 0.03 285)` | Botón secundario, en violeta pastel (spec 0057) |
| `secondary-foreground` | `oklch(0.38 0.12 285)` | `oklch(0.90 0.05 285)` | Texto sobre `secondary` |
| `muted-foreground` | `oklch(0.51 0 0)` | `oklch(0.72 0 0)` | Texto secundario |
| `primary` | `oklch(0.56 0.16 285)` | `oklch(0.78 0.10 285)` | Acción principal, violeta más suave (spec 0057) |
| `primary-foreground` | `oklch(0.985 0 0)` | `oklch(0.145 0 0)` | Texto sobre `primary` |
| `accent` | `oklch(0.95 0.03 285)` | `oklch(0.30 0.06 285)` | Elemento seleccionado o bajo el cursor |
| `accent-foreground` | `oklch(0.45 0.16 285)` | `oklch(0.90 0.05 285)` | Texto sobre `accent` |
| `destructive` | `oklch(0.52 0.22 27.3)` | `oklch(0.704 0.191 22.2)` | Errores y acciones destructivas |
| `border` | `oklch(0.922 0 0)` | `oklch(1 0 0 / 10%)` | Separadores (decorativos) |
| `input` | `oklch(0.62 0 0)` | `oklch(0.52 0 0)` | Borde de campos (contraste ≥ 3:1) |
| `ring` | `oklch(0.62 0.15 285)` | `oklch(0.78 0.10 285)` | Foco visible |
| `sidebar` | `oklch(0.985 0 0)` | `oklch(0.205 0 0)` | Menú lateral |
| `canvas` | `oklch(0.97 0.006 285)` | `oklch(0.12 0.006 285)` | Fondo detrás de los paneles de la bandeja (spec 0039) |
| `private` | `oklch(0.97 0.045 88)` | `oklch(0.28 0.05 85)` | Fondo de las notas internas (spec 0039) |
| `private-foreground` | `oklch(0.42 0.09 70)` | `oklch(0.88 0.08 88)` | Texto e icono sobre `private` |
| `success` | `oklch(0.52 0.13 150)` | `oklch(0.72 0.14 150)` | Estado correcto (entregado, en plazo) |
| `warning` | `oklch(0.50 0.13 65)` | `oklch(0.78 0.13 75)` | Aviso (espera larga, SLA cerca) |

Las variantes `*-foreground` que falten (`card`, `popover`, `sidebar`) igualan a `foreground`; las `sidebar-*` igualan a sus equivalentes generales.

**Contraste comprobado (2026-12-08, 2026-12-24 para los tokens de la spec 0039 y 2026-12-26 para los de la spec 0057):** blanco sobre `primary` claro 4,7:1, tinta sobre `primary` oscuro 9,7:1; el texto cumple AA (≥ 4,5:1) y los bordes de campo y el foco cumplen ≥ 3:1 en los dos temas. `warning` y `success` sobre `background` superan 5:1; `private-foreground` sobre `private`, 7:1.

Colores de estado de entrega, canal y SLA: se definen en las specs que los usan (0012, 0015, 0029).

## 2. Tipografía
- Geist (licencia OFL), servida por la propia app desde `@fontsource-variable/geist` (ADR-0048): ningún pedido sale a otro dominio. Si no carga, la del sistema: `system-ui, -apple-system, "Segoe UI", Roboto, sans-serif`.
- Monoespaciada: `ui-monospace, SFMono-Regular, Menlo, monospace`.

| Uso | Tamaño / interlínea | Peso |
|---|---|---|
| Texto base e interfaz | 14 / 20 px | 400 |
| Secundario y ayudas | 12 / 16 px | 400 |
| Título de sección | 16 / 24 px | 600 |
| Título de página | 20 / 28 px | 600 |

Los tamaños se declaran en `rem` para respetar el zoom y el tamaño de letra del navegador.

## 3. Medidas
- Espaciado: escala de 4 px de Tailwind.
- Altura de controles: 32 px; 40 px en las pantallas de acceso.
- Radio base `--radius: 0.75rem` (spec 0057; antes 0.5rem).
- Sombras en elementos flotantes (menús, cajón) y una sombra mínima (`shadow-sm`) en los paneles de la bandeja sobre `canvas` (spec 0039).

## 4. Layout
| Zona | Ancho |
|---|---|
| Menú lateral | riel de iconos de 48 px y columna de la sección de 240 px; plegado, solo el riel (spec 0057) |
| Páginas | todo el ancho del área principal, como libredesk (spec 0057); los formularios largos de un paso tras otro, hasta 896 px |
| Formularios | campos cortos en columnas de al menos 18rem, como el FormGrid de libredesk (`FieldSet grid`, `FieldGroup grid` o `FIELD_GRID`); textos largos, casillas y botones ocupan la fila; los botones no se estiran |
| Pestañas | estilo shadcn: fondo gris suave y la pestaña elegida en blanco con sombra (`TabList` y `Tab` de `@omni/ui`) |
| Lista | 340 px (400 px desde 1536 px de ventana) |
| Conversación | resto |
| Panel de contacto | 320 px, plegable |
| Contenido de ajustes | máximo 720 px |

Puntos de corte: por debajo de **768 px** el menú es un cajón y las columnas se apilan; el panel de contacto se muestra desde 1280 px.

## 5. Movimiento
Solo `transform` y `opacity`, 150–200 ms, sin librerías de animación; con `prefers-reduced-motion` no hay animación (ADR-0023).

## 6. Componentes base de `packages/ui`
De shadcn/ui: Button, Input, Label, Field, Select, Card, Alert, Badge, DropdownMenu, Sidebar (usa Sheet en móvil), Sheet, Tooltip, Skeleton, Separator, Table, AlertDialog, Avatar, Empty.
Propios: `AppColumns` (lista, conversación, panel), `PageHeader` y `PageContainer`, `SectionCard` (bloque de ajustes con su título), `TextField` y `SelectField` (campo con etiqueta y error enlazados), `FormError` y `FormStatus`, `ConfirmDialog`.

Un componente nuevo entra cuando una pantalla lo necesita, no antes.
