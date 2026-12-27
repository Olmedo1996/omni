# Apariencia de la empresa (spec 0057)

Cómo probar en local el menú nuevo y el tema propio de una empresa.

## Menú y páginas anchas
1. `make dev` y entra con el usuario de prueba.
2. A la izquierda está el riel de íconos (Bandeja, Buscar, Contactos, Recordatorios, Informes, Mis métricas y Ajustes). Pasa el puntero sobre cada uno para ver su nombre.
3. **Ajustes** abre la columna con los grupos. Cada grupo se pliega tocando su título.
4. El botón de la cabecera pliega la columna y deja solo el riel; en el teléfono los dos van en el cajón.

## Tema de la empresa
1. Como administrador, abre *Ajustes → Empresa → Apariencia*.
2. Elige un color de las muestras, el selector o escribe su código (`#0f8a7e`). La vista previa cambia al momento.
3. Elige el redondeo y el tamaño de letra, y toca **Guardar apariencia**.
4. Abre otra ventana con otra persona de la empresa y recarga: ve el mismo color y redondeo.
5. **Volver al tema de Omni** deja el violeta, el radio medio y la letra normal (hay que guardar).

## Logo y favicon
1. En la misma página, en **Logo y favicon**, elige un PNG, JPEG o WebP de hasta 512 KB para cada uno.
2. El logo para fondo claro aparece arriba del menú con el tema claro; el de fondo oscuro, con el oscuro (si falta uno, se usa el otro).
3. El favicon reemplaza el de Omni en la pestaña del navegador.
4. **Quitar** deja la imagen de Omni. Un SVG o una imagen más grande no se acepta.

Un agente o un supervisor ven la página pero no pueden cambiarla, y no tienen la entrada en el menú.
