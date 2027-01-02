# 0086 · Sistema visual del rediseño

**Estado:** Approved · **Módulo dueño:** web (`@omni/ui`) · **Depende de:** 0006, 0039, 0057 · **Fecha:** 2027-01-02

## 1. Problema
El rediseño de la interfaz que Diego armó en el artefacto «Omni: rediseño de la interfaz» (tablero «Sistema visual»)
cambia la base de todas las pantallas: colores con un tinte azul, estados suaves para éxito, IA y aviso, una letra nueva,
otra escala de tamaños y radios más chicos en los controles. Hoy `@omni/ui` usa grises puros, un violeta como acento,
Geist, texto de 14 px y el mismo radio de 12 px para botones y tarjetas. Las pantallas nuevas (partes 2 a 8 del
rediseño) necesitan esa base primero; sin ella, cada una inventaría sus propios colores.

## 2. Objetivos / No objetivos
**Objetivos**
- Los tokens del tablero «Sistema visual» en `web/packages/ui/src/styles.css`, en claro y en oscuro.
- Estados suaves (`*-soft` y `*-soft-foreground`) para primario, éxito, IA, aviso y peligro, y los colores de gráficos.
- La escala de letra del diseño: 26 cifras, 18 título de página, 14 título de sección, 13 interfaz, 12 ayuda.
- Radios: 8 px controles, 12 px tarjetas y diálogos, 14 px paneles de contenido.
- Controles de 32 px, 40 px en el celular.
- Letra Inter, servida por la app (como Geist hoy, ADR-0052).
- Componentes base con las variantes del diseño: botón `ai` y `success`, etiquetas suaves, pestañas subrayadas.
- Ningún color literal de Tailwind en los estados de la app: todos pasan a tokens.
- El color propio de cada empresa (apariencia) sigue funcionando sobre la base nueva.

**No objetivos**
- El menú de 7 secciones (parte 2), la bandeja (parte 3) y las demás pantallas: cada parte tiene su spec.
- El widget del sitio web: usa el color de cada empresa y su propia hoja (spec 0028).
- Cambiar el contenido o el comportamiento de una pantalla.

## 3. Actores, tenant y permisos
Sin cambios: es solo presentación. La apariencia de cada empresa (spec 0057) se sigue leyendo de la sesión.

## 4. Flujos
1. Cualquier pantalla usa los tokens semánticos (`bg-success-soft`, `text-ai-soft-foreground`, `rounded-lg`, `text-section`).
2. Una empresa con color propio: `themeVars` sigue pisando `--primary`, `--accent`, `--ring`, `--secondary` y `--canvas`;
   `--primary-soft` es un alias de `--accent`, así que los chips y la selección siguen el color de la empresa.
3. Modo oscuro: los mismos nombres con los valores oscuros del artefacto.

## 5. Modelo de datos
Ninguno.

## 6. API y contratos
Ninguno. Contrato interno de `@omni/ui`:
- `Button` suma `variant="ai"` y `variant="success"`; `destructive` pasa a los tokens suaves.
- `Badge` suma `primary`, `success`, `ai` y `warning`; `secondary` pasa a gris neutro; el radio pasa a 6 px.
- `TabList` suma `variant`: `line` (subrayada, por defecto) y `segmented` (la píldora de shadcn de la spec 0057).
- Utilidades nuevas: `text-section`, `text-figure`, `shadow-pop`, colores `*-soft`, `ai`, `chart-1`, `chart-2`.

## 7. Eventos, jobs y tiempo real
Ninguno.

## 8. UI
Tokens (valores en OKLCH, convertidos de los hex del artefacto):

| Token | Claro | Oscuro |
|---|---|---|
| `foreground` | `#1f2333` | `#e8eaf4` |
| `muted-foreground` | `#5a6178` | `#a3aac0` |
| `border` | `#e3e6f0` | `#2b3042` |
| `canvas` | `#f4f5fb` | `#11131c` |
| `sidebar` | `#f8f9fd` | `#141722` |
| `primary` | `#5163cf` | `#a6b3ff` |
| `primary-soft` / `-foreground` | `#e8ecfe` / `#3a4aae` | `#282f55` / `#c6cfff` |
| `success` / `-soft` / `-soft-foreground` | `#2f9e74` / `#dcf5e9` / `#14604a` | `#6fcfa8` / `#17372c` / `#98e4c5` |
| `ai` / `-soft` / `-soft-foreground` | `#7c55d4` / `#f1ebfe` / `#653bb8` | `#b99cf8` / `#2f2552` / `#d2bfff` |
| `warning` / `-soft` / `-soft-foreground` | `#c98a1f` / `#fdf1da` / `#7c4c08` | `#e5b362` / `#3a2d18` / `#f3cf92` |
| `destructive-soft` / `-foreground` | `#fde8ec` / `#a32741` | `#41212b` / `#ffb6c4` |

Tres valores se apartan del artefacto para cumplir WCAG AA, anotados en `docs/design/tokens.md`:
- `input` (borde de campos): el artefacto usa `#d3d8e6` (1,4:1 sobre blanco); queda en 3,3:1 (criterio 1.4.11).
- `ring` (foco) en claro: de `#8b9af0` (2,6:1) a 3,8:1.
- `destructive` en claro: de `#cf4560` (4,5:1 justo) a 5,1:1, porque es el color de los mensajes de error.

Las notas internas (`private`) pasan a ser un alias del aviso suave, como en el artefacto.
La letra del cuerpo baja de 14 a 13 px (`text-sm`); los campos siguen en 16 px en el celular para que iOS no acerque.

## 9. Casos borde y errores
- Empresa con un color claro (amarillo): `themeVars` ya pone texto oscuro y un `--accent` propio; los chips usan ese
  `--accent`, así que el contraste se mantiene.
- Letra grande de la apariencia (106,25 %): los tamaños están en `rem`, crecen juntos.
- Sin la letra descargada: `system-ui` como respaldo.

## 10. Seguridad y privacidad
La letra se sirve desde la propia app: ningún pedido a otro dominio (ADR-0052).

## 11. Rendimiento y escala
Inter variable pesa ~48 KB en `woff2` por rango de caracteres y se carga por `unicode-range`; no cuenta en el
presupuesto de JavaScript (ADR-0048). Sin código nuevo en el paquete inicial.

## 12. Accesibilidad
Contraste comprobado (texto ≥ 4,5:1, bordes de campo y foco ≥ 3:1) en los dos temas; ver §8 y `tokens.md`.
Controles de 40 px en el celular (objetivo táctil). Las pestañas siguen el patrón WAI-ARIA de la spec 0057.

## 13. Observabilidad
No aplica.

## 14. Alternativas
- **Copiar el `omni.css` del artefacto:** es una hoja de diseño con clases propias; duplicaría Tailwind. Se traducen sus
  valores a tokens.
- **Seguir con Geist:** el artefacto de Diego usa Inter y su diseño manda.
- **Cambiar `text-base` a 14 px:** rompería los campos de 16 px del celular; se suma `text-section`.

## 15. Preguntas abiertas
Ninguna: el diseño es de Diego y lo aprobó el 2027-01-02.

## 16. Plan de pruebas
- `make check` (tipos, lint, pruebas unitarias, presupuesto del paquete).
- Pruebas de la apariencia de la empresa (`appearance.test.ts`) sin cambios de comportamiento.
- E2E en CI: las pantallas existentes siguen funcionando con los nuevos componentes.
- Manual: claro, oscuro y una empresa con color propio, en escritorio y celular.
