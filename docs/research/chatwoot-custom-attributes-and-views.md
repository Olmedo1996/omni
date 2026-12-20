# Chatwoot: atributos personalizados y vistas guardadas

> Referencia de comportamiento para la spec 0038. Chatwoot v4.20.3. Solo se lee comportamiento, nunca `enterprise/`. Se cita como `ruta:línea @v4.20.3`.

## 1. Atributos personalizados

### Definiciones
- Una tabla por cuenta, `custom_attribute_definitions`, con nombre visible, clave, descripción, tipo, modelo, lista de valores y un patrón opcional con su ayuda (`app/models/custom_attribute_definition.rb:1-22 @v4.20.3`, `db/schema.rb:1204-1219 @v4.20.3`).
- Modelos: conversación, contacto y empresa (`custom_attribute_definition.rb:48 @v4.20.3`). Tipos en el modelo: texto, número, moneda, porcentaje, enlace, fecha, lista y casilla (`:49`); la pantalla solo ofrece texto, número, enlace, fecha, lista y casilla (`app/javascript/dashboard/routes/dashboard/settings/attributes/constants.js:7-14 @v4.20.3`).
- La clave es única por cuenta y modelo (`custom_attribute_definition.rb:39-42 @v4.20.3`) y no puede pisar un campo estándar (estado, prioridad, email…) (`:25-30, 93-98`).
- Solo los administradores crean, editan y borran definiciones; los agentes las leen (`app/policies/custom_attribute_definition_policy.rb:1-21 @v4.20.3`).
- Cambiar o borrar una definición sincroniza el formulario previo del chat web, que puede pedir atributos al visitante (`custom_attribute_definition.rb:52-53, 64-70 @v4.20.3`; `app/models/channel/web_widget.rb:34-37 @v4.20.3`).

### Valores
- Se guardan en una columna `jsonb custom_attributes` de contactos y conversaciones (`db/schema.rb:822, 854 @v4.20.3`).
- El servidor **no** valida los valores contra la definición: el controlador de contactos mezcla el objeto que llega con el que había (`app/controllers/api/v1/accounts/contacts_controller.rb:187-201 @v4.20.3`). Un número puede guardarse como texto, o una opción que no está en la lista.
- Borrar una definición no borra los valores ya guardados: quedan en el `jsonb` sin nombre ni tipo (no hay limpieza en `custom_attribute_definition.rb @v4.20.3`).
- Se editan en el panel de la conversación y en la ficha del contacto (`app/javascript/dashboard/routes/dashboard/conversation/customAttributes/CustomAttributes.vue @v4.20.3`).

### Dónde se usan
- Filtros de conversaciones y de contactos, con operadores según el tipo; los numéricos admiten mayor y menor (`app/services/filters/custom_attribute_filter_helper.rb:1-75 @v4.20.3`).
- Condiciones de las automatizaciones (`app/services/automation_rules/condition_validation_service.rb @v4.20.3`).
- Formulario previo del chat web (ver arriba) e importación de contactos por CSV (`app/services/data_imports/csv/contact_writer.rb @v4.20.3`).

## 2. Vistas guardadas («custom views» y segmentos)

- Tabla `custom_filters` con nombre, tipo (conversación, contacto o informe) y la consulta en `jsonb`, de una persona en una cuenta (`app/models/custom_filter.rb:1-23 @v4.20.3`, `db/schema.rb:1221-1231 @v4.20.3`).
- Son **personales**: cada persona ve, edita y borra solo las suyas (`app/controllers/api/v1/accounts/custom_filters_controller.rb:30-41 @v4.20.3`). No se pueden compartir con el equipo.
- Hasta 1000 por persona (`lib/limits.rb:11 @v4.20.3`).
- Aparecen en la barra lateral, debajo de las carpetas de conversaciones y de contactos (`app/javascript/dashboard/components-next/sidebar/Sidebar.vue:257-272 @v4.20.3`), y se crean desde el filtro avanzado con «Guardar vista» (`app/javascript/dashboard/components-next/filter/SaveCustomView.vue @v4.20.3`).

### El filtro
- Campos de conversación: estado, prioridad, agente, bandeja, equipo, contacto, número, campaña, etiquetas, idioma del navegador, página de origen, fecha de creación y de última actividad, más los atributos personalizados (`app/javascript/dashboard/components-next/filter/provider.js:110-295 @v4.20.3`).
- Cada condición se une a la siguiente con Y u O (`app/javascript/dashboard/components-next/filter/ConditionRow.vue:86-97 @v4.20.3`), y el servidor las concatena en orden, sin paréntesis (`app/services/filter_service.rb:185-190 @v4.20.3`): «A o B y C» depende de cómo lo lea la base de datos, y la persona no lo ve.
- La consulta guardada no se revalida contra cambios posteriores: si se borra un atributo, la condición deja de aplicarse sin aviso (`custom_attribute_filter_helper.rb:4-10 @v4.20.3`, devuelve vacío cuando no encuentra la definición).
- Muestra el número de no leídas por vista, con una caché que se invalida al cambiar vistas o atributos (`app/models/custom_filter.rb:25-51 @v4.20.3`).

## 3. Qué tomamos y qué cambiamos

- Tomamos: definiciones por empresa para contactos y conversaciones, con los seis tipos que muestra su pantalla; edición en el panel y la ficha; filtro por campos estándar y atributos; vistas guardadas en la barra lateral para conversaciones y contactos.
- Cambiamos:
  - El servidor valida cada valor contra su definición (tipo, opciones de la lista, longitud).
  - Borrar un atributo borra sus valores, después de mostrar cuántos hay, en lugar de dejarlos huérfanos.
  - Un filtro sin ambigüedad: Y entre campos distintos y O entre los valores de un mismo campo, en lugar de una cadena de Y/O sin paréntesis.
  - Vistas personales y, además, vistas que un admin comparte con toda la empresa.
  - Una vista guardada que nombra un atributo borrado lo dice, en lugar de dejar de filtrar en silencio.
