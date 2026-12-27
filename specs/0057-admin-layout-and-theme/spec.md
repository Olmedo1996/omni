# 0057 · Ajustes agrupados, páginas anchas y tema de la empresa

**Estado:** Approved · **Módulo dueño:** web (shell y `@omni/ui`); tenancy para el tema guardado · **Fecha:** 26 de diciembre de 2026

## 1. Problema
Diego pidió (26 de diciembre) mejorar la UI y la UX de todo Omni:
- Los formularios y las tablas de ajustes quedan angostos en el centro (`PageContainer` limita todo a 672 px).
- Los ajustes son 18 entradas sueltas en el mismo menú que la bandeja, sin grupos.
- El estilo se ve duro: violeta saturado, radio chico, avatares de colores fuertes en la lista.
- No hay forma de darle a la empresa su identidad (color, redondeo, tamaño de letra, logo).

libredesk agrupa los ajustes en un submenú Admin y usa todo el ancho; su color de marca se fija al compilar. Chatwoot no deja cambiar colores del panel. Ver `docs/research/ui-admin-and-theme-libredesk-chatwoot.md`.

## 2. Objetivos / No objetivos
**Objetivos**
- Un riel de íconos con una segunda columna por sección: la bandeja con su submenú (ya existe) y **Admin** con grupos plegables.
- Páginas de ajustes que usan el ancho: formularios en dos columnas, ayuda a la derecha, tablas con barra de búsqueda y botón principal.
- Un estilo nuevo por defecto: primario pastel, más redondeado, lista de conversaciones sobria.
- Un tema por empresa que la persona administradora guarda: color principal, redondeo, tamaño de letra, logo (claro y oscuro) y favicon, con vista previa.

**No objetivos**
- Cambiar el claro/oscuro/sistema por persona (ya existe y se queda en el menú de la persona).
- Tema del widget (tiene su color por bandeja, spec 0028) o del centro de ayuda (puede usar el logo más adelante).
- Logo en la pantalla de inicio de sesión: una persona puede tener varias empresas y el inicio de sesión es antes de elegirla.
- Fuentes propias subidas por la empresa.

## 3. Actores, tenant y permisos
- Todas las personas de la empresa ven el tema de la empresa activa.
- Solo administradores cambian el tema (`settings.manage`, el mismo permiso de General).
- El menú Admin muestra a cada persona solo las páginas que su rol permite (mismas reglas de hoy, spec 0056).
- Todo con el tenant de la sesión.

## 4. Flujos
### Principal
1. El riel de la izquierda tiene Bandeja, Buscar, Contactos, Recordatorios, Informes y **Admin**, más avisos y la persona abajo. Cada ícono abre su columna; la del menú de hoy pasa a ser la de la bandeja.
2. **Admin** abre grupos plegables, con el grupo de la página actual abierto:
   - **Empresa:** General, Apariencia, Inicio de sesión.
   - **Canales:** Bandejas.
   - **Conversaciones:** Atributos, SLA, Automatizaciones.
   - **Productividad:** Respuestas, Macros.
   - **Equipo:** Miembros, Roles, Equipos, Registro de auditoría.
   - **IA:** Proveedores y modelos, Conocimiento, Centro de ayuda.
   - **Integraciones:** Claves de API y webhooks.
3. Perfil y Avisos quedan en el grupo **Tu cuenta** de Ajustes, y Perfil también en el menú de la persona (abajo del riel), junto al tema claro/oscuro.
4. *Admin → Empresa → Apariencia*: color principal (selector y campo hex, con muestras pastel), redondeo (cuadrado, suave, medio, redondo), tamaño de letra (chico, normal, grande), logo para fondo claro y para fondo oscuro, favicon. Una vista previa (botón, campo, fila de la lista, insignia) cambia mientras se edita; **Guardar** lo aplica a toda la empresa y **Volver al tema de Omni** lo deshace.

### Alternativos y de fallo
- Un color sin contraste suficiente con el texto del botón: se ajusta solo el texto (blanco o tinta) y, si ninguno llega a 4.5:1, el formulario lo marca y no guarda.
- Dos administradores guardan a la vez: el segundo recibe 409 y vuelve a cargar.
- Imagen de otro tipo o muy grande: 422 con el motivo.
- Pantallas angostas: el riel y la columna se pliegan en el menú lateral de hoy (hoja), como en el teléfono.

## 5. Reglas de negocio e invariantes
- Valores por defecto (el tema de Omni nuevo): primario pastel violeta, radio medio, letra normal, sin logo.
- Color: `#rrggbb`. Omni genera las variables claras y oscuras (primario, texto sobre primario, acento, anillo de foco) en OKLCH con el mismo tono; nunca guarda CSS libre.
- Redondeo: cuatro valores (0.25, 0.5, 0.75 y 1 rem). Tamaño de letra: tres valores (13, 14 y 15 px de base).
- Logo y favicon: PNG, JPEG o WebP (sin SVG, que puede llevar scripts), hasta 512 KB, logo hasta 1024×256 px y favicon cuadrado hasta 256 px; se guardan en el almacenamiento de archivos (spec 0029) y se sirven con caché e invalidación por versión.
- Páginas de ajustes: contenido hasta 1280 px, alineado a la izquierda de la columna; formularios en dos columnas desde 1024 px de ancho; la columna de ayuda (280 px) aparece desde 1280 px y si no, va arriba del formulario.
- Lista de conversaciones: avatar sin foto en gris con iniciales, nombre, asunto o último mensaje en una línea, íconos pequeños de canal y prioridad, no leídos con el nombre en negrita y un número pequeño; la selección usa el fondo de acento suave, sin barras de color.

## 6. Concurrencia e idempotencia
- El tema lleva `version`; guardar la pide (409 si cambió).
- Subir un logo reemplaza el anterior en la misma transacción que sube la versión; el archivo viejo se borra después.

## 7. Contratos
- `GET /api/v1/tenant/appearance` (cualquier miembro): `primary_color`, `radius`, `font_size`, `logo_light_url`, `logo_dark_url`, `favicon_url`, `version`.
- `PUT /api/v1/tenant/appearance` (admin): los tres valores y `version`.
- `PUT /api/v1/tenant/appearance/images/{kind}` (admin, `kind` = `logo_light`, `logo_dark`, `favicon`): el archivo; `DELETE` del mismo camino lo quita.
- `GET /api/v1/tenant/appearance/images/{kind}?v=<version>`: la imagen (miembros de la empresa).
- `GET /me/tenants` suma `appearance_version` para que el panel sepa si su copia está al día.
- Errores: 409 `version_conflict`, 422 `validation_failed` (color, radio, letra), 422 `image_invalid`.

## 8. Datos
- Tabla `tenant_appearance` (`tenant_id` PK, `primary_color`, `radius`, `font_size`, `logo_light_key`, `logo_dark_key`, `favicon_key`, `version`, `updated_at`), con RLS. Sin fila = tema de Omni.
- Las imágenes en el almacenamiento de archivos bajo una clave por empresa.

## 9. UX
- Riel de 48 px con íconos y su nombre al pasar el puntero; columna de 240 px plegable con el botón de la cabecera.
- Encabezado de página con título a la izquierda, botón principal a la derecha y descripción debajo.
- Tablas a todo el ancho con encabezados ordenables donde ya hay orden, filas de 48 px y menú «⋯» por fila.
- El tema se aplica antes del primer dibujo con la última copia guardada en el navegador y se actualiza al llegar la de la API, para que no parpadee.
- Accesibilidad: el riel es una navegación con nombre; los grupos son botones con `aria-expanded`; el contraste de los colores generados se comprueba.

## 10. Observabilidad y auditoría
- Auditoría: `company.appearance_changed` (campos de antes y después; las imágenes figuran como «cambió»).
- Sin métricas nuevas.

## 11. Tests
- Dominio (web): generación de variables desde un color y comprobación de contraste; valores fuera de lista.
- Integración: guardar con versión, conflicto, imágenes válidas e inválidas, solo administradores, aislamiento de las rutas nuevas.
- Panel: menú Admin por rol, apariencia con vista previa, ancho de páginas.
- E2E: un administrador cambia el color y el redondeo, otra persona de la empresa ve el cambio al recargar.

## 12. Criterios de aceptación
- En 1920 px, una página de ajustes usa al menos 1200 px.
- Un agente no ve en Admin lo que su rol no permite.
- Guardar un tema cambia el color del botón principal de todas las personas de la empresa, y no el de otra empresa.

## 13. Rollout
- PR1: riel con columnas, menú Admin agrupado, perfil y avisos en el menú de la persona, páginas anchas y estilo nuevo por defecto (lista de conversaciones incluida).
- PR2: tema de la empresa sin imágenes (color, redondeo y tamaño de letra: datos, API, Apariencia con vista previa, aplicación antes del primer dibujo).
- PR3: logo claro, logo oscuro y favicon (almacenamiento de archivos y rutas de imágenes).

## 14. Clarificaciones
Recomendaciones revisadas y aprobadas según la regla de trabajo de Diego («Continúa automáticamente», 24 de diciembre de 2026):
1. Riel con columna por sección, como libredesk, en vez de un menú único más largo.
2. Grupos de Admin propios de Omni (los siete de §4), no los de libredesk tal cual.
3. Perfil y avisos al menú de la persona.
4. Tema por empresa, no por bandeja: la bandeja ya tiene su color en el widget.
5. Color validado por contraste y variantes generadas, nunca CSS libre.
6. Sin SVG en logos.
7. Dos PR: primero el diseño, después el tema.

## 15. Preguntas abiertas
- Orden: si va antes o después de la prioridad por tono del cliente (plan 07, punto 6). Recomendación: antes, porque cambia todas las pantallas que vienen después.

## 16. Notas de implementación (PR1)
- El menú vive en `web/apps/dashboard/src/app/layout/nav.ts` (función pura, con su test): `railEntries` da las secciones del riel y `settingsGroups` los grupos de Ajustes por rol; los grupos sin páginas no se muestran.
- El riel (48 px) y la columna (240 px) están en una sola navegación «Principal». Plegar el menú deja solo el riel; en pantallas angostas los dos van en el cajón de siempre.
- La columna muestra los grupos de Ajustes en `/settings/*` y, en el resto, los equipos y las vistas guardadas de la bandeja (los mismos de antes).
- El aviso y el menú de la persona van al pie del riel en su forma de icono.
- `PageContainer` llega a 1280 px alineado a la izquierda (`size="form"` deja 768 px para formularios largos, como el alta de bandeja). `SectionCard` pone el título a la izquierda y los campos a la derecha desde 1280 px, con los campos hasta 768 px; `PageHeader` acepta `actions` para el botón principal.
- Tokens nuevos en `docs/design/tokens.md`: primario `oklch(0.56 0.16 285)` (blanco encima 4,7:1), secundario y acento pastel, radio 0.75rem.
- Lista de conversaciones: avatar sin foto en gris para todos y sin la barra de color de la abierta.
- E2E: el helper `openSettings` abre una página de Ajustes desde el riel; el perfil se abre desde el menú de la persona.

## 17. Notas de implementación (PR2)
- Datos: columnas nuevas en `tenants` (`primary_color`, `ui_radius`, `ui_font_size`, `appearance_version`), no una tabla aparte: `tenants` es global y ya se lee por empresa. La apariencia tiene su propia versión, así guardar la apariencia y los ajustes generales a la vez no choca.
- API: `GET` y `PUT /api/v1/tenant/appearance` con los tres valores y `version` (el `PUT` manda la apariencia completa). Las rutas de imágenes quedan para la parte 3.
- El servidor solo valida el formato (`#rrggbb` y los pasos). El panel elige el texto sobre el color (blanco si llega a 4,5:1, si no tinta), así que nunca hay un color que no se pueda usar.
- El panel genera desde el color, con el mismo tono en OKLCH, el primario oscuro, el anillo, el acento, el secundario y el fondo de la bandeja (`domain/appearance.ts`, con test). El tamaño de letra cambia el `font-size` de la raíz (15, 16 o 17 px) y todo lo que está en rem lo sigue.
- La hoja de estilo de la empresa se guarda en el navegador y se pone en `main.tsx` antes del primer dibujo; `CompanyThemeSlot` en el shell la cambia por la actual de la API.
- La vista previa aplica las variables solo a su bloque; nada cambia hasta guardar.

## 18. Notas de implementación (PR3)
- Las tres imágenes van en la fila de la empresa (`bytea` en `tenants`, como el logo del centro de ayuda), no en el almacenamiento de archivos: son pocas y chicas (512 KB cada una) y así no dependen de S3.
- Se reconocen por sus primeros bytes (PNG, JPEG o WebP); SVG nunca. No se miden las dimensiones: el panel las muestra con un alto máximo y `object-contain`.
- `images_version` cambia con cada imagen y va en la dirección (`?v=`), así se guardan en caché un año sin quedar viejas. Cambiar una imagen no toca la versión de los colores, así el formulario no pierde lo que se estaba editando.
- Rutas: `GET`, `POST` y `DELETE /api/v1/tenant/appearance/images/{kind}` (`POST` en vez de `PUT`, como el logo del centro de ayuda). La apariencia suma `logo_light_url`, `logo_dark_url` y `favicon_url`.
- El logo va arriba de la columna del menú, el del tema en uso o el único que haya; el favicon de la empresa reemplaza el de Omni mientras está abierto su panel.

## 19. Ajustes después de probarlo (Diego, 2026-12-27)
- El contenido seguía viéndose estrecho: ahora cada página usa todo el ancho del área principal, como libredesk (que no pone tope y deja una columna de ayuda opcional a la derecha). Se quitaron los topes de 1280 px en `PageContainer`, de 768 px dentro de `SectionCard` y los de búsqueda, informes, Mis métricas, encuestas, respuestas automáticas y contactos. `size="form"` queda en 896 px para el alta de bandeja.
- Las pestañas no se parecían a las de shadcn: un solo componente `TabList` y `Tab` en `@omni/ui`, con el aspecto de shadcn y las teclas de WAI-ARIA (flechas, Inicio y Fin), usado en las 10 pantallas con pestañas.
- Atajos como libredesk: las teclas con Alt (leídas por la tecla física, así funcionan con Option en Mac) actúan sobre la conversación abierta y funcionan mientras se escribe: `Alt + J/K` mover, `Alt + R` respuesta, `Alt + N` nota, `Alt + E` resolver, `Alt + O` reabrir, `Alt + A` asignármela, `Alt + X` marcarla. `Ctrl/⌘ + /` abre la lista, ahora agrupada. Con un diálogo o menú abierto no hacen nada. La paleta muestra el atajo junto a cada acción. Guía: `docs/guides/shortcuts/README.md`.
