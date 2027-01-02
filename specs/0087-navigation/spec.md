# 0087 · Menú por secciones y búsqueda global

**Estado:** Approved · **Módulo dueño:** web (`app/layout`, con search) · **Depende de:** 0032, 0057, 0086 · **Fecha:** 2027-01-02

## 1. Problema
El menú de hoy (spec 0057) tiene un riel de 10 entradas sueltas (Bandeja, Buscar, Contactos, Recordatorios, Llamadas,
Informes, Mis métricas, Campañas, Embudo, Ajustes) y mete en Ajustes cosas del día a día: respuestas, macros, reglas,
SLA, IA, conocimiento, catálogo. El rediseño de Diego (artefacto «Omni: rediseño de la interfaz», tablero «Navegación»)
ordena todo en secciones con su panel y una búsqueda global con Ctrl K.

## 2. Objetivos / No objetivos
**Objetivos**
- Riel de 56 px con: Buscar (Ctrl K), Bandeja, Contactos, Ventas, Automatización e IA, Informes y Ajustes; al pie,
  mostrar u ocultar el panel, avisos y tu cuenta.
- Panel de la sección de 216 px con sus páginas en grupos, como en el diseño.
- Las páginas que cambian de sección tienen dirección nueva (`/sales/…`, `/automation/…`); las viejas redirigen.
- Buscar con Ctrl K: páginas del menú al instante, contactos y conversaciones desde 2 letras, y «Ver todos».
- En el celular, una barra al pie con las 4 primeras secciones y «Más», que abre el menú completo.
- El contenido es un panel con bordes redondeados sobre el fondo, unido al panel de la sección.

**No objetivos**
- La página Inicio (parte 4, spec propia): la sección Inicio entra con ella.
- Los filtros de la Bandeja con cuentas en el panel (Mías, Sin asignar…), la parte 3.
- Cobros, Horarios y Asignación en el panel: sus pantallas llegan en la parte 7.
- El modo de menú ancho con etiquetas en el escritorio: el celular lo tiene en «Más»; en el escritorio el panel de la
  sección cumple ese papel.

## 3. Actores, tenant y permisos
Cada página conserva quién la ve (specs 0019, 0022, 0024, 0031, 0033, 0034, 0038, 0040, 0041, 0043, 0050, 0056, 0057,
0059, 0060, 0066, 0067, 0071). Una sección sin nada que la persona pueda abrir no aparece (Ventas sin embudo ni
campañas). Informes abre el resumen a quien tiene `reports.read` y «Mis métricas» al resto. La búsqueda solo muestra lo
que la persona puede ver (spec 0032).

## 4. Flujos
1. **Ir a una sección:** el riel abre la primera página que la persona puede ver; el panel muestra el resto.
2. **Ocultar el panel:** el botón del pie del riel lo oculta y lo muestra; se recuerda en el dispositivo (spec 0057).
3. **Buscar:** Ctrl K (o Cmd K) desde cualquier lugar, o el botón del riel. Flechas, Enter y Esc.
4. **Dirección vieja:** `/settings/sla` lleva a `/automation/sla` con la misma consulta, sin dejar la vieja en el
   historial.
5. **Celular:** la barra del pie lleva a Bandeja, Contactos, Ventas y Automatización; «Más» abre el menú completo.

## 5. Modelo de datos
Ninguno.

## 6. API y contratos
Sin cambios de API. Direcciones que cambian:

| Antes | Ahora |
|---|---|
| `/settings/automations` | `/automation/rules` |
| `/settings/automations/flows/$flowId` | `/automation/flows/$flowId` |
| `/settings/sla`, `/settings/replies`, `/settings/macros` | `/automation/sla`, `/automation/replies`, `/automation/macros` |
| `/settings/ai`, `/settings/knowledge` (y `/help-center`) | `/automation/ai`, `/automation/knowledge` |
| `/pipeline/…`, `/settings/pipelines` | `/sales/pipeline/…`, `/sales/pipelines` |
| `/campaigns/…`, `/settings/consent`, `/settings/catalog` | `/sales/campaigns/…`, `/sales/consent`, `/sales/catalog` |

La tabla vive en `shared/routing/moved.ts`; `app/routes/moved-routes.ts` crea una redirección por fila y por lo que
cuelga de ella.

## 7. Eventos, jobs y tiempo real
Ninguno.

## 8. UI
- Riel: fondo `canvas`, íconos de 36 px con su nombre en la ayuda; la sección actual en `primary-soft`.
- Panel: fondo `sidebar`, borde y radio de 14 px del lado izquierdo; arriba el logo y el cambio de empresa, después el
  nombre de la sección (no es un título: la página tiene el suyo) y sus grupos.
- Grupos: Bandeja (equipos, vistas, Seguimiento: Llamadas y Recordatorios); Ventas (Embudo, Informe del embudo,
  Campañas, Catálogo, Bajas y altas, Etapas del embudo); Automatización e IA (Automatización: Reglas y SLA; Atajos del
  equipo: Respuestas y Macros; Inteligencia artificial: Asistente y modelos, Conocimiento); Informes (Resumen, Mis
  métricas y una entrada por pestaña); Ajustes (Empresa; Canales y datos; Equipo; Tu cuenta).
- Búsqueda: diálogo de 576 px a 12 % del alto, con grupos Páginas, Contactos y Conversaciones.
- Celular (< 768 px): barra de 56 px al pie; el menú completo es una columna con las etiquetas y las páginas de la
  sección actual debajo.

## 9. Casos borde y errores
- Sin empresa: el riel tiene Inicio (bienvenida) y Ajustes (perfil), como antes.
- La búsqueda falla o tarda: las páginas siguen apareciendo; los resultados se ven al llegar.
- Enlace viejo guardado en favoritos o en un correo: redirige.

## 10. Seguridad y privacidad
Nada nuevo: la búsqueda usa la API de la spec 0032 con la sesión.

## 11. Rendimiento y escala
La búsqueda y su texto cargan la primera vez que se abre (ADR-0023). El panel no pide datos nuevos.

## 12. Accesibilidad
- `nav` «Principal» y «Secciones»; panel como región con nombre.
- Búsqueda como combobox con listbox (WAI-ARIA), el foco no sale del cuadro.
- El botón de búsqueda anuncia su atajo (`aria-keyshortcuts`).

## 13. Observabilidad
No aplica.

## 14. Alternativas
- **Conservar las direcciones viejas:** menos cambios, pero `/settings/sla` dentro de Automatización confunde al
  compartir un enlace. Se movieron con redirección.
- **Menú propio sin los componentes de `@omni/ui`:** se conservó `Sidebar` (estado recordado, cajón del celular,
  foco) y se cambió lo que tiene adentro.

## 15. Preguntas abiertas
Ninguna: el diseño es de Diego y lo aprobó el 2027-01-02.

## 16. Plan de pruebas
- `nav.test.ts`: secciones, grupos y permisos por rol; `moved.test.ts`: redirecciones.
- `shell.test.tsx`: secciones, Ctrl K, menú del celular.
- `palette.test.ts`: búsqueda de páginas sin acentos.
- E2E en CI: `openSettings` va a la sección de cada página; recorridos de roles, informes, embudo y celular.
