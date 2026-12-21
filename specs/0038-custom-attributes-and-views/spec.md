# 0038 · Atributos personalizados y vistas guardadas

**Estado:** Approved · **Módulos dueños:** `attributes` (nuevo: definiciones de atributos) y `views` (nuevo: vistas guardadas); los valores viven en `contacts` y `conversations`, que validan contra `attributes` por su paquete raíz · **Fecha:** 2026-12-20

## 1. Problema

Cada empresa necesita guardar datos propios de sus clientes y de sus casos: el número de pedido, el plan contratado, la fecha de renovación, si el cliente es mayorista. Hoy omni solo tiene nombre, email y teléfono en el contacto, y prioridad y etiquetas en la conversación (spec 0018). Lo demás termina escrito en notas, donde no se puede filtrar.

Además, la bandeja solo tiene pestañas fijas (Mías, Sin asignar, Abiertas, Resueltas, En riesgo) y el filtro por equipo. No se puede filtrar por bandeja, prioridad, etiqueta ni fecha, y cada persona repite el mismo recorrido varias veces al día para encontrar «los urgentes de WhatsApp de mi equipo».

El plan lo pide en la fase de organizar conversaciones («etiquetas, atributos personalizados, prioridad, snooze», `docs/plan/06_ROADMAP_FASES.md:88`) y la búsqueda lo dejó para esta spec (`specs/0032-search/spec.md:34`).

Chatwoot tiene las dos cosas (`docs/research/chatwoot-custom-attributes-and-views.md`), pero no valida los valores contra la definición, deja valores huérfanos al borrar un atributo, encadena Y/O sin paréntesis en el filtro y sus vistas son solo personales.

## 2. Objetivos / No objetivos

**Objetivos**
- **Atributos personalizados** para contactos y conversaciones: un admin los define (nombre, clave, tipo, descripción, opciones) y cualquiera que pueda editar el contacto o la conversación les pone valor.
- **Validación en el servidor** de cada valor contra su definición.
- **Filtro de la bandeja** por campos estándar y por atributos, en la URL, sin tener que guardarlo.
- **Vistas guardadas** de conversaciones en la barra lateral: personales y, si un admin quiere, compartidas con la empresa (pregunta 6).
- **Vistas de contactos** (segmentos) con el mismo filtro sobre la lista de contactos (pregunta 8).

**No objetivos** (ver §15)
- Atributos de empresa u organización: omni no tiene ese objeto.
- Atributos en el formulario previo del chat web y en las condiciones de las automatizaciones: van en una spec siguiente (pregunta 5).
- Importar contactos por CSV con atributos: no hay importación todavía.
- Contadores de no leídas por vista (pregunta 7).
- Atributos calculados o con fórmulas.

## 3. Actores, tenant y permisos

| Acción | admin | supervisor | agente |
|---|---|---|---|
| Ver las definiciones de atributos | sí | sí | sí |
| Crear, editar y borrar definiciones | sí | no | no |
| Poner o quitar el valor de un atributo de contacto | sí | sí | sí (`contacts.write`) |
| Poner o quitar el valor de un atributo de conversación | sí | sí | sí, en las bandejas que ve (`conversations.write`) |
| Filtrar y crear vistas personales | sí | sí | sí |
| Compartir una vista con la empresa | sí | no | no |

- Permiso nuevo `attributes.manage` (admin).
- Todo dato lleva `tenant_id` de la sesión. Una vista, propia o compartida, **nunca amplía** lo que una persona ve: el filtro se aplica sobre sus bandejas visibles, igual que la lista de hoy.
- Un agente que abre una vista compartida ve solo las conversaciones de sus bandejas.

## 4. Flujos

### Principal: definir un atributo
1. **Ajustes → Atributos**, pestañas **Contactos** y **Conversaciones**. **Nuevo atributo**: nombre visible, clave (se propone a partir del nombre: `numero_pedido`), tipo, descripción opcional y, para el tipo lista, sus opciones.
2. La clave y el tipo no cambian después (pregunta 3). El nombre, la descripción y las opciones de una lista sí.

### Principal: poner un valor
1. En el panel derecho de la conversación hay una sección **Atributos** con los de la conversación; en la ficha del contacto (y en el panel de contacto de la conversación), los del contacto.
2. Cada atributo se edita en su lugar con el control de su tipo: texto, número, fecha, lista desplegable, casilla o enlace. Guardar valida en el servidor; un error lo dice junto al campo.
3. El historial del contacto y la línea de tiempo de la conversación registran qué atributo cambió (sin el valor, como hoy con nombre, email y teléfono).

### Principal: filtrar la bandeja
1. Junto a las pestañas de la bandeja, **Filtrar** abre el constructor: se agregan condiciones eligiendo un campo (bandeja, agente, equipo, prioridad, etiqueta, SLA, fecha de creación, última actividad, o un atributo de conversación o del contacto), un operador según el tipo y uno o varios valores.
2. Las condiciones de campos distintos se cumplen todas (Y); los valores de una misma condición son alternativas (O) (pregunta 7). Arriba de la lista se ven como chips que se pueden quitar.
3. El filtro va en la URL: se puede copiar y compartir el enlace.

### Principal: guardar una vista
1. Con un filtro aplicado, **Guardar vista**: nombre y, para un admin, «Compartir con toda la empresa».
2. La vista aparece en la barra lateral bajo **Vistas** (las compartidas, en su propio grupo). Al abrirla, la bandeja aplica el filtro sobre la pestaña elegida.
3. Editar el filtro de una vista abierta ofrece **Actualizar vista** o **Guardar como nueva**.

### Principal: vistas de contactos
1. La lista de contactos suma el mismo botón **Filtrar** con los campos del contacto (creado, bloqueado, canal) y sus atributos, y **Guardar vista**.

### Alternativos y de fallo
- **Valor que no cumple el tipo** (texto en un número, opción que no está en la lista, enlace sin `https://`): `422 invalid_attribute_value` con el campo.
- **Atributo que no existe** en el pedido: `422 unknown_attribute`.
- **Dos personas cambian atributos distintos de la misma conversación a la vez**: se guardan los dos (§6).
- **Se borra un atributo** que una vista usa: la vista muestra «Esta vista usa un atributo que ya no existe» y la condición se quita al guardarla de nuevo; mientras tanto se ignora y la vista lo dice (pregunta 3).
- **Se quita una opción de una lista** que ya tiene valores: no se permite mientras haya valores con esa opción; la pantalla dice cuántos (pregunta 3).
- **Vista compartida que el admin borra**: desaparece de la barra lateral de todos en el próximo refresco.
- **Clave que choca con un campo estándar** (`email`, `status`…): `422 reserved_attribute_key`.

## 5. Reglas de negocio e invariantes

1. Definición: `(tenant_id, model, key)` única; `model` es `contact` o `conversation`; clave de 1 a 40 caracteres `[a-z0-9_]`, que empieza con letra; nombre visible de 1 a 60; hasta **50 atributos por modelo** y empresa; una lista tiene de 1 a 50 opciones de hasta 60 caracteres, sin repetir.
2. Tipos (pregunta 2): `text` (hasta 500 caracteres, una línea), `number` (decimal, hasta 15 dígitos), `date` (fecha sin hora, `YYYY-MM-DD`), `list` (una de las opciones), `checkbox` (sí/no), `link` (URL `https://` de hasta 2000 caracteres).
3. Los valores se guardan en `custom_attributes jsonb` de `contacts` y `conversations`, como `{clave: valor}` con el tipo JSON que corresponde (número como número, casilla como booleano). Un valor vacío **quita** la clave; nunca se guarda `null` ni `""`.
4. El servidor valida cada valor contra la definición vigente dentro de la misma transacción que lo guarda (pregunta 4).
5. Borrar una definición borra sus valores de todos los contactos o conversaciones de la empresa, en un job por lotes encolado en la misma transacción; mientras corre, la clave ya no se muestra ni se acepta.
6. Una lista guarda el **id estable** de la opción, no su texto, así renombrar una opción no cambia los valores guardados.
7. Vista: nombre de 1 a 60 caracteres, única por dueño (o por empresa si es compartida); hasta **50 vistas personales** por persona y **30 compartidas** por empresa; un filtro tiene hasta **15 condiciones** y cada condición hasta **50 valores**.
8. El filtro se guarda como un objeto validado por el servidor (no como SQL): `{conditions: [{field, op, values}]}`. Al aplicarlo se traduce a consultas parametrizadas; nunca se concatena texto del usuario en el SQL.
9. Unir contactos (spec 0037): el contacto que queda conserva sus valores y toma los del otro en los atributos que tiene vacíos; deshacer devuelve los de antes.
10. Eliminar los datos personales de un contacto (spec 0007) borra también sus atributos.

## 6. Concurrencia e idempotencia

- **Valores:** `PATCH /contacts/{id}/attributes` y `PATCH /conversations/{id}/attributes` cambian **solo las claves enviadas** con `custom_attributes = custom_attributes || $cambios` (y `- $claves` para quitar) bajo el bloqueo de fila que ya usan (ADR-0022). Dos personas que cambian atributos distintos no se pisan; si cambian el mismo, gana la última. No piden `If-Match`, igual que las etiquetas (spec 0018), porque un atributo no entra en conflicto con un cambio de estado.
- **Definición borrada a la vez que alguien guarda un valor:** la validación lee la definición con `FOR SHARE` en la misma transacción; el borrado espera o el guardado falla con `422 unknown_attribute`. El job de limpieza corre después y no puede dejar una clave borrada.
- **Opción quitada a la vez que alguien la elige:** el mismo `FOR SHARE` sobre la definición; quitar la opción comprueba con `EXISTS` que nadie la usa, dentro de la transacción con la definición bloqueada `FOR UPDATE`.
- **Límites (50 atributos, 50 vistas):** se cuentan con la fila de la empresa o de la persona bloqueada, no con un mutex.
- **Repetir un guardado** con los mismos valores no cambia nada ni escribe historial.

## 7. Contratos

Atributos (`attributes.manage` para escribir, `contacts.read` para leer):
- `GET /api/v1/attributes?model=contact|conversation` → lista de definiciones.
- `POST /api/v1/attributes` `{model, key, name, type, description?, options?}` → `201`.
- `PATCH /api/v1/attributes/{id}` `{name?, description?, options?}` (con `If-Match`) → `200`. Quitar una opción en uso: `409 attribute_option_in_use` con `meta.count`.
- `DELETE /api/v1/attributes/{id}` → `204`; la respuesta previa `GET /attributes/{id}/usage` dice cuántos valores se borrarán.

Valores:
- `PATCH /api/v1/contacts/{id}/attributes` `{set: {clave: valor}, unset: [clave]}` (`contacts.write`) → `200 Contact`.
- `PATCH /api/v1/conversations/{id}/attributes` igual (`conversations.write`) → `200 Conversation`.
- `Contact` y `Conversation` suman `custom_attributes`.

Filtro:
- `GET /api/v1/conversations` suma `filter`: el objeto del filtro en JSON codificado en la URL (además de `status`, `assignee` y los parámetros de hoy). `GET /api/v1/contacts` igual.
- Campos de conversación: `inbox`, `assignee` (persona o `none`), `team`, `priority`, `tag`, `sla` (`at_risk`, `breached`), `created_at`, `last_activity_at`, `attr.<clave>` y `contact.attr.<clave>`. De contacto: `created_at`, `blocked`, `channel` (proveedor de sus identidades) y `attr.<clave>`.
- Operadores según el tipo: `is`, `is_not` (listas de valores), `contains` (texto), `gt`, `lt`, `between` (número y fecha), `before_days`, `within_days` (fechas relativas), `set`, `not_set`.
- Errores: `422 invalid_filter` con qué condición falla.

Vistas (`views`):
- `GET /api/v1/views?type=conversation|contact` → las propias y las compartidas.
- `POST /api/v1/views` `{type, name, filter, shared?}` → `201` (`shared` solo admin).
- `PATCH /api/v1/views/{id}` `{name?, filter?}` → `200`; `DELETE /api/v1/views/{id}` → `204`. Una vista compartida solo la cambia o borra un admin; una personal, su dueño.

Tiempo real: cambiar valores publica `conversation.updated` (como etiquetas y prioridad); los cambios de definiciones y vistas compartidas publican `attributes.changed` y `views.changed` en el canal de la empresa para refrescar la pantalla.

Límites de frecuencia: `attributes_write_user` 60 por minuto para valores; `views_write_user` 30 por minuto.

## 8. Datos

- `attribute_definitions(id, tenant_id, model, key, name, type, description, options jsonb, version, created_at, updated_at)`, única `(tenant_id, model, key)`, RLS forzada.
- `contacts.custom_attributes jsonb NOT NULL DEFAULT '{}'` y `conversations.custom_attributes jsonb NOT NULL DEFAULT '{}'`, con `CHECK (jsonb_typeof(custom_attributes) = 'object')` y un tope de tamaño (8 KB).
- Índices GIN `jsonb_path_ops` sobre `custom_attributes` para `is` y `set`; los rangos de número y fecha filtran después de los índices de empresa y estado que ya existen. Se mide con el banco de carga de la spec 0016 antes de agregar índices por expresión.
- `saved_views(id, tenant_id, owner_user_id NULL, type, name, filter jsonb, created_at, updated_at)`: `owner_user_id` nulo es una vista compartida; únicas `(tenant_id, owner_user_id, type, lower(name))` y `(tenant_id, type, lower(name)) WHERE owner_user_id IS NULL`; RLS forzada.
- Migración nueva; ninguna fusionada se edita. Los `jsonb` nuevos arrancan vacíos.

### Referencia Chatwoot y mejoras
Ver `docs/research/chatwoot-custom-attributes-and-views.md`. Tomamos las definiciones por modelo con sus tipos visibles, la edición en el panel y las vistas en la barra lateral. Cambiamos: validación en el servidor, borrado de valores al borrar un atributo, filtro sin ambigüedad Y/O, vistas compartidas por admins, aviso cuando una vista usa un atributo borrado y opciones de lista con id estable.

## 9. UX

- **Ajustes → Atributos**: tabla por modelo (nombre, clave, tipo, cuántos valores), crear y editar en un panel lateral, borrar con confirmación que dice cuántos valores se borran.
- **Panel de la conversación**: sección **Atributos** plegable debajo de **Acciones**; los vacíos se muestran como «Agregar …» en gris.
- **Ficha del contacto y panel de contacto**: lo mismo para los del contacto.
- **Bandeja**: botón **Filtrar** junto a las pestañas; chips de condiciones activas; **Guardar vista**. En la barra lateral, **Vistas** (personales) y **Vistas de la empresa** (compartidas), con menú para renombrar o borrar.
- **Contactos**: el mismo **Filtrar** y **Guardar vista**, con sus vistas en la parte de arriba de la lista.
- Todo carga en diferido con la bandeja, la ficha y los ajustes: el primer bundle no crece (está en 250,0 de 250 KB).
- Textos en es (referencia) y en.

## 10. Observabilidad y auditoría

- Crear, editar y borrar una definición y compartir una vista quedan en el registro de seguridad de la empresa (quién y cuándo).
- Métrica de duración de las listas con filtro (`omni_list_filter_seconds` por tipo) para ver si hace falta un índice nuevo.
- Nunca se registran valores de atributos en logs: pueden ser datos personales.

## 11. Tests

- Dominio: validación por tipo, claves reservadas, normalización de valores vacíos, traducción del filtro a condiciones.
- Integración: CRUD de definiciones con permisos; valores en contacto y conversación; borrar una definición limpia los valores; quitar una opción en uso; filtro por cada campo y operador; vistas personales y compartidas; una vista compartida no muestra conversaciones de bandejas que la persona no ve; unir contactos con atributos.
- Concurrencia: dos `PATCH` de atributos distintos a la vez quedan los dos; borrar una definición mientras se guarda un valor; quitar una opción mientras se elige.
- Aislamiento: todas las operaciones nuevas y las tablas `attribute_definitions` y `saved_views` en `tests/isolation`.
- Web: constructor del filtro, controles por tipo, vistas en la barra lateral; E2E: crear un atributo, ponerle valor, filtrar por él y guardar la vista.

## 12. Criterios de aceptación

1. Un admin crea un atributo de conversación «Número de pedido» (texto) y uno de contacto «Plan» (lista Básico/Pro).
2. Un agente pone «Pro» al contacto y «A-1234» a la conversación; un número en el campo de una lista se rechaza con el error junto al campo.
3. La bandeja filtrada por «Plan es Pro» y «Prioridad alta o urgente» muestra solo esas conversaciones, y el enlace copiado abre el mismo filtro.
4. La vista guardada aparece en la barra lateral; la compartida por un admin aparece para todos, cada uno con sus bandejas.
5. Borrar «Número de pedido» avisa cuántos valores se borran, los borra y la vista que lo usaba lo dice.
6. El primer bundle sigue en 250 KB o menos.

## 13. Rollout

- Sin flag: nada cambia hasta que alguien crea un atributo o un filtro.
- Migración nueva compatible hacia atrás.
- Permiso `attributes.manage` en el rol admin.

## 14. Clarificaciones

- P1–P8 (§15) → R: Diego aprobó las 8 recomendaciones tal como están (2026-12-21): atributos en contactos y conversaciones; seis tipos; clave y tipo fijos, opciones con id estable y borrado de valores tras mostrar cuántos hay; validación en el servidor; panel, ficha y filtros ahora, automatizaciones y chat web después; vistas personales y compartidas por admins; Y entre campos y O dentro de un campo, sin contadores; vistas también en contactos.

## 15. Preguntas abiertas

1. **Objetos con atributos.** ¿Contactos y conversaciones, sin empresas u organizaciones? *Recomiendo que sí*: omni no tiene objeto empresa, y crear uno solo para esto sería otra spec. Chatwoot tiene un tercer modelo de empresa, pero sus atributos casi no se usan fuera de la ficha.
2. **Tipos.** ¿Texto, número, fecha, lista, casilla y enlace, sin moneda ni porcentaje ni patrón propio de validación? *Recomiendo que sí*: son los seis que muestra la pantalla de Chatwoot (moneda y porcentaje existen en su modelo pero no se ofrecen). El patrón con expresión regular se puede sumar después si alguien lo pide; mal escrito bloquea a los agentes.
3. **Cambios y borrado.** ¿La clave y el tipo quedan fijos después de crear el atributo; renombrar una opción de lista no cambia los valores; quitar una opción en uso no se permite; y borrar un atributo borra sus valores después de mostrar cuántos hay? *Recomiendo que sí*: cambiar el tipo rompería los valores guardados, y Chatwoot deja valores huérfanos que siguen ocupando espacio y aparecen en las exportaciones sin nombre.
4. **Validación.** ¿El servidor rechaza un valor que no cumple su tipo (`422`), también por la API? *Recomiendo que sí*: Chatwoot acepta cualquier cosa y después un filtro numérico falla o ignora filas. Validar al guardar hace que los filtros y los informes sean confiables.
5. **Dónde se usan ahora.** ¿En esta spec, el panel, la ficha y los filtros; y en una spec siguiente, las condiciones y acciones de las automatizaciones y el formulario previo del chat web? *Recomiendo que sí*: ya es una spec grande (dos módulos nuevos y el filtro), y las automatizaciones y el chat web tienen sus propias reglas de validación y de permisos. Separarlo deja algo usable antes.
6. **Vistas compartidas.** ¿Vistas personales para todos y, además, vistas que un admin comparte con toda la empresa? *Recomiendo que sí*: en Chatwoot cada persona arma las mismas vistas a mano. Una vista compartida nunca muestra conversaciones de bandejas que la persona no ve, así que no abre accesos.
7. **Lógica del filtro.** ¿Y entre condiciones de campos distintos y O entre los valores de una misma condición, sin contador de conversaciones por vista? *Recomiendo que sí*: cubre «urgentes o altas, de WhatsApp, de mi equipo» sin la ambigüedad de Chatwoot, que encadena Y/O sin paréntesis. El contador por vista obliga a una caché que se invalida con cada cambio; se puede sumar después midiendo el costo.
8. **Vistas de contactos.** ¿Incluimos también el filtro y las vistas guardadas en la lista de contactos (por atributos, creado, bloqueado y canal)? *Recomiendo que sí*: usa el mismo constructor y las mismas vistas, así que agrega poco trabajo, y sin él los atributos de contacto solo se ven abriendo cada ficha.

## 16. Notas de implementación

Decisiones tomadas al implementar, dentro de lo aprobado:

- **Versión en el cuerpo.** `PATCH /attributes/{id}` lleva `version` en el cuerpo, como SLA y respuestas, en lugar de `If-Match`. Un cambio con una versión vieja responde `409 version_conflict`.
- **Valores sin versión.** `PATCH /contacts/{id}/attributes` y `/conversations/{id}/attributes` cambian solo las claves enviadas bajo el bloqueo de la fila y no suben la versión del contacto ni de la conversación, así dos personas que cambian atributos distintos guardan los dos (§6).
- **Atributo borrado en un filtro.** El servidor deja fuera las condiciones sobre un atributo que ya no existe (`attr.` o `contact.attr.` con una clave desconocida) en lugar de responder `422`, así una vista guardada o un enlace viejo siguen funcionando. La barra del filtro lo dice («Esta vista usa un atributo que ya no existe; esa condición se ignora.») y al guardar la vista de nuevo la condición se quita. Un campo estándar desconocido sigue siendo `422 invalid_filter`.
- **Clave en limpieza.** Borrar un atributo encola `attributes.purge_values`, que quita los valores por tandas de 500. Mientras queden valores, crear otro atributo con la misma clave responde `409 attribute_key_being_cleaned`.
- **Filtro en la dirección.** `?filter=` lleva el JSON del filtro y `?view=` la vista abierta, en la bandeja y en contactos. Abrir una conversación, volver a la lista o cambiar de pestaña conserva los dos. Un enlace escrito a mano con el JSON sin comillas también se acepta.
- **Vistas en la barra lateral.** Las vistas de la bandeja están en el menú, en **Vistas** y **Vistas de la empresa**, con un menú para renombrar o borrar (las compartidas solo un admin). Las de contactos están arriba de la lista, con **Todos** para quitar el filtro.
- **Historial.** El historial del contacto dice «Atributos cambiados: clave, clave». La línea de tiempo de la conversación todavía no se muestra en la pantalla (pendiente desde 0024), pero el evento `attributes_changed` con sus `fields` ya se guarda.
- **Carga inicial.** Todo lo nuevo carga en diferido. Para hacer lugar, los textos de los ajustes de equipos pasaron a cargarse con sus páginas; el primer bundle queda en 250,0 KB.

Pendiente para una spec siguiente, como se decidió en P5: condiciones y acciones de las automatizaciones sobre atributos, el formulario previo del chat web, contadores por vista y atributos en los informes.
