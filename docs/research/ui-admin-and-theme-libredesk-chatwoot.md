# Ajustes agrupados, ancho de las páginas y tema de la empresa: libredesk y Chatwoot

Fecha: 26 de diciembre de 2026. Solo comportamiento y diseño visible: no se copia código (libredesk es AGPL; de Chatwoot no se lee `enterprise/`).

## Qué pidió Diego
- Los formularios y tablas de ajustes quedan angostos en el centro: deben usar el ancho.
- Los ajustes deben ser una sección Admin con un submenú por grupos, como la bandeja con su submenú.
- Estilo más vivo pero minimalista: botones en color pastel y más redondeados; la lista de conversaciones sin colores fuertes.
- Una sección de tema guardable para toda la empresa: color principal, redondeo, tamaño de letra, logo.

## Omni hoy
- `PageContainer` limita toda página de ajustes a `max-w-2xl` (672 px) centrada: en una pantalla de 1920 px queda un tercio usado.
- El menú lateral mezcla la navegación (Bandeja, Buscar, Contactos, Informes) con 18 entradas de ajustes en una sola lista larga, sin grupos.
- Colores: primario violeta saturado (`oklch(0.511 0.262 277)`), radio 0.5 rem. La lista de conversaciones pinta el avatar sin foto con un color fuerte por contacto (`avatarTone`).
- El tema claro, oscuro o del sistema es por persona y ya existe. No hay tema por empresa; el widget tiene su propio color (spec 0028).

## libredesk (fork pdf3rn)
- Riel de íconos a la izquierda (Bandeja, Contactos, Informes, Admin). Cada ícono abre su propio submenú en una segunda columna: la bandeja muestra Mis conversaciones, Menciones, Sin asignar, Todas, bandejas de equipo y vistas; Admin muestra grupos plegables.
- Grupos de Admin: Workspace (General, horarios, SLA), Help center, IA, Canal (bandejas, plantillas de WhatsApp), Conversaciones (estados, autorresolver, etiquetas, atributos, vistas compartidas), Productividad (macros, automatizaciones), Compañeros (agentes, equipos, roles, registro de actividad), Notificaciones, Seguridad (SSO, 2FA), Integraciones (webhooks, enlaces de contexto). Al entrar a un grupo se despliega y marca el elemento activo.
- Páginas de Admin: el contenido usa casi todo el ancho; los formularios van en una grilla de dos columnas (`FormGrid`), con una columna angosta de ayuda a la derecha (`AdminSplitLayout`). Las tablas llevan arriba una barra con búsqueda y el botón principal a la derecha (`AdminToolbar`), y encabezados ordenables.
- Marca: en General hay «Branding» con URL del logo y del favicon. El color de la marca se fija al compilar (`brand/brand.json`): un color base genera las variables claras y oscuras y comprueba el contraste del texto sobre el botón (WCAG AA 4.5:1). No se cambia desde el panel.
- Lista de conversaciones sobria: foto o iniciales en gris, nombre, asunto en una línea, último mensaje, íconos pequeños de canal y prioridad; el contador de no leídos es un círculo pequeño. Sin fondos de color por fila.
- Menú de la persona: tema (sistema, claro, oscuro), ausente, cuenta, atajos, salir.

## Chatwoot (v4.21.0, edición libre)
- Ajustes en una página con su propio menú lateral (Cuenta, Agentes, Equipos, Bandejas, Etiquetas, Atributos, Automatizaciones, Bots, Macros, Respuestas, Integraciones, Aplicaciones, Auditoría en la edición paga, SLA en la paga). El menú principal cambia a ese listado al entrar a Ajustes.
- Las tablas y formularios de ajustes ocupan una columna de ancho medio, no todo el ancho.
- No hay tema por cuenta en el panel: logo, nombre y colores son de la instalación (Super Admin, variables `LOGO`, `BRAND_NAME`) y los colores solo se cambian recompilando. El widget sí tiene color por bandeja.
- Problemas que se repiten en sus foros: el menú de ajustes crece sin orden, y la marca propia solo se logra tocando la instalación.

## Qué tomamos y qué mejoramos
- Tomamos: riel de íconos con submenú por sección, grupos de Admin, páginas anchas con grilla de dos columnas y columna de ayuda, barra de tabla con búsqueda y botón, lista de conversaciones sobria.
- Mejoramos: el tema es de cada empresa y se cambia desde el panel con vista previa (libredesk y Chatwoot lo fijan al compilar o en la instalación); el color se valida por contraste y genera solo las variantes clara y oscura; el radio y el tamaño de letra también son de la empresa; el logo y el favicon se suben, no se pegan como URL.
