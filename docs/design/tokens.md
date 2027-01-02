# Tokens de diseño

> Fuente única de colores, tipografía y medidas (tarea 0.10, spec 0006). El código los declara como variables CSS en `web/packages/ui`; si cambian allí, cambian aquí en el mismo PR. Estilo: sobrio y compacto, grises neutros y un solo acento índigo (`UX_PRINCIPLES.md` §4).

## 1. Color
Nombres de shadcn/ui más `success`, `ai` y `warning`, con sus variantes suaves (spec 0086, tablero «Sistema visual» del
artefacto del rediseño). Valores en OKLCH, convertidos de los hex del artefacto. Los componentes usan siempre el nombre
semántico, nunca un color literal de Tailwind.

| Token | Claro | Oscuro | Uso |
|---|---|---|---|
| `background`, `card`, `popover` | `oklch(1 0 0)` | `oklch(0.224 0.022 272.7)` | Fondo de paneles, tarjetas y menús |
| `foreground` | `oklch(0.26 0.031 273.3)` | `oklch(0.938 0.014 277.1)` | Texto |
| `muted`, `secondary` | `oklch(0.964 0.008 271.3)` | `oklch(0.267 0.029 272.8)` | Fondos suaves, botón secundario |
| `muted-foreground` | `oklch(0.495 0.038 271.7)` | `oklch(0.74 0.033 271.6)` | Texto secundario |
| `primary` | `oklch(0.543 0.167 272.5)` | `oklch(0.785 0.109 276.1)` | Acción principal |
| `primary-foreground` | `oklch(1 0 0)` | `oklch(0.228 0.058 275.1)` | Texto sobre `primary` |
| `accent` = `primary-soft` | `oklch(0.945 0.025 275.9)` | `oklch(0.319 0.068 274)` | Elemento elegido, chip primario |
| `accent-foreground` = `primary-soft-foreground` | `oklch(0.456 0.16 271.7)` | `oklch(0.864 0.067 276.6)` | Texto sobre `accent` |
| `success` | `oklch(0.626 0.118 163.5)` | `oklch(0.785 0.108 165.3)` | Punto, barra o icono de «bien» |
| `success-soft` / `-foreground` | `oklch(0.949 0.031 165.3)` / `oklch(0.438 0.08 168.7)` | `oklch(0.309 0.043 168.7)` / `oklch(0.861 0.087 166.8)` | Chip «pagado», «entregado» |
| `ai` | `oklch(0.557 0.187 293.6)` | `oklch(0.754 0.132 297.7)` | Lo que hace o sugiere la IA |
| `ai-soft` / `-foreground` | `oklch(0.95 0.026 300.3)` / `oklch(0.474 0.186 293.5)` | `oklch(0.301 0.079 291.1)` / `oklch(0.842 0.09 298.1)` | Chip y respuesta del asistente |
| `warning` | `oklch(0.68 0.135 74.3)` | `oklch(0.796 0.115 77.9)` | Punto o barra de aviso |
| `warning-soft` / `-foreground` | `oklch(0.962 0.033 83.7)` / `oklch(0.461 0.098 67.4)` | `oklch(0.306 0.039 78.5)` / `oklch(0.871 0.088 80.3)` | Espera larga, SLA cerca, resaltado |
| `private` / `-foreground` | = `warning-soft` / `-foreground` | = `warning-soft` / `-foreground` | Notas internas (spec 0039) |
| `destructive` | `oklch(0.56 0.18 12.7)` | `oklch(0.748 0.125 8)` | Errores |
| `destructive-soft` / `-foreground` | `oklch(0.949 0.023 4.5)` / `oklch(0.478 0.159 14)` | `oklch(0.294 0.051 0.7)` / `oklch(0.848 0.086 6.4)` | Botón y chip de peligro |
| `border` | `oklch(0.926 0.014 272.7)` | `oklch(0.312 0.033 272.3)` | Separadores (decorativos) |
| `input` | `oklch(0.646 0.035 272)` | `oklch(0.535 0.044 272)` | Borde de campos (≥ 3:1) |
| `ring` | `oklch(0.62 0.15 273)` | `oklch(0.645 0.137 274.8)` | Foco visible (≥ 3:1) |
| `sidebar` | `oklch(0.982 0.005 275)` | `oklch(0.207 0.022 272.5)` | Panel de la sección |
| `canvas` | `oklch(0.971 0.008 278.6)` | `oklch(0.189 0.019 274.8)` | Fondo detrás de los paneles |
| `chart-1`, `chart-2` | `primary`, `success` | `ring`, `oklch(0.636 0.105 165.9)` | Series de los gráficos |

Como texto, un estado usa su `-soft-foreground` (los colores sólidos de `success` y `warning` no llegan a 4,5:1 sobre
blanco). Sombra de lo que flota (menús, diálogos): `shadow-pop`.

**Diferencias con el artefacto, por contraste (2027-01-02):** `input` (el artefacto usa `#d3d8e6`, 1,4:1) queda en 3,3:1;
`ring` en claro pasa de 2,6:1 a 3,8:1; `destructive` en claro pasa de 4,5:1 justo a 5,1:1. El resto es el del artefacto.

**Contraste comprobado (2027-01-02):** blanco sobre `primary` 5,2:1 y tinta sobre `primary` oscuro 8,6:1; `muted-foreground`
6,2:1 sobre blanco y 5,5:1 sobre `muted`; cada `-soft-foreground` sobre su `-soft` entre 6,1:1 y 9:1 en los dos temas.

Colores de estado de entrega, canal y SLA: se definen en las specs que los usan (0012, 0015, 0029) con estos tokens.

## 2. Tipografía
- Inter variable (licencia OFL), servida por la propia app desde `@fontsource-variable/inter` (ADR-0052): ningún pedido
  sale a otro dominio. Si no carga, la del sistema: `system-ui, -apple-system, "Segoe UI", Roboto, sans-serif`.
- Monoespaciada: `ui-monospace, SFMono-Regular, Menlo, monospace`.

| Uso | Clase | Tamaño / interlínea | Peso |
|---|---|---|---|
| Cifra de un tablero | `text-figure` | 26 / 32 px | 600 |
| Título de página | `text-lg` | 18 / 28 px | 600 |
| Título de sección | `text-section` | 14 / 20 px | 600 |
| Texto de la interfaz y de los mensajes | `text-sm` | 13 / 20 px | 400 |
| Ayuda, horas y datos secundarios | `text-xs` | 12 / 16 px | 400 |

Los tamaños se declaran en `rem` para respetar el zoom y el tamaño de letra del navegador. Los campos usan 16 px en el
celular (`text-base md:text-sm`) para que iOS no acerque la página.

## 3. Medidas
- Espaciado: escala de 4 px de Tailwind.
- Altura de controles: 32 px; 40 px en el celular (`max-md`).
- Radios desde `--radius` (12 px; la empresa puede elegir otro en Apariencia): `rounded-sm` 4 px, `rounded-md` 6 px
  (ítems de menú, chips), `rounded-lg` 8 px (controles), `rounded-xl` 12 px (tarjetas y diálogos), `rounded-2xl` 14 px
  (paneles de contenido).
- Sombras: `shadow-pop` en lo que flota (menús, diálogos) y una mínima (`shadow-sm`) en los paneles sobre `canvas`.

## 4. Layout
| Zona | Ancho |
|---|---|
| Menú lateral | riel de 56 px y panel de la sección de 216 px; plegado, solo el riel; en el celular, barra al pie con «Más» (spec 0087) |
| Páginas | todo el ancho del área principal, como libredesk (spec 0057); los formularios largos de un paso tras otro, hasta 896 px |
| Formularios | campos cortos en columnas de al menos 18rem, como el FormGrid de libredesk (`FieldSet grid`, `FieldGroup grid` o `FIELD_GRID`); textos largos, casillas y botones ocupan la fila; los botones no se estiran |
| Pestañas | subrayadas para las de una página o panel (`TabList`, por defecto); la píldora de shadcn (`variant="segmented"`) para cambiar de vista (spec 0086) |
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
