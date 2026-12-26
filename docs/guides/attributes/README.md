# Atributos y vistas: cómo probarlo en local

> Estado en omni: spec 0038. Sin flag. **Ajustes → Atributos** lo ven los administradores; poner valores puede cualquiera que edite contactos y conversaciones; filtrar y guardar vistas, todos.

Qué trae:

- **Atributos** propios de la empresa para contactos y para conversaciones, de seis tipos: texto, número, fecha, lista, casilla y enlace. La clave se propone a partir del nombre y, con el tipo, no cambia después.
- **Valores** en el panel derecho de la conversación (los de la conversación y los del contacto) y en la ficha del contacto, editados en su lugar. El servidor valida cada valor según su tipo.
- **Filtrar** en la bandeja y en contactos: condiciones sobre bandeja, agente, equipo, prioridad, etiqueta, SLA, fechas y atributos. Las condiciones se cumplen todas; los valores de una misma condición son alternativas. El filtro va en la dirección.
- **Vistas guardadas**: personales para todos y compartidas con la empresa por un admin. Una vista compartida nunca muestra conversaciones de bandejas que la persona no ve.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
2. Para la bandeja necesitas conversaciones. Lo más rápido es WhatsApp con el Meta falso: sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`), crea la bandeja y manda dos mensajes de clientes distintos:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"Ana López","text":"Hola, ¿dónde está mi pedido?"}'
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550002","name":"Bruno Díaz","text":"Quiero cambiar de plan"}'
   ```

## Paso 1 · Crear atributos

1. Menú **Atributos** (en Ajustes), pestaña **Contactos** → **Nuevo atributo**: nombre «Plan», tipo **Lista**, opciones «Básico» y «Pro». La clave propuesta es `plan`. **Crear atributo**.
2. Pestaña **Conversaciones** → **Nuevo atributo**: nombre «Número de pedido», tipo **Texto**. La clave propuesta es `numero_pedido`.
3. Prueba los errores: la clave `email` dice «Esa clave es de un campo estándar.»; una lista sin opciones, «Una lista necesita al menos una opción.».

## Paso 2 · Poner valores

1. Abre la conversación de Ana. En el panel derecho, **Atributos** muestra «Agregar Número de pedido»: escribe «A-1234» y **Guardar**. En **Atributos del contacto**, elige «Pro» en Plan.
2. Abre la ficha de Ana (**Ver contacto**): el Plan dice «Pro». El **Historial** dice «Atributos cambiados: plan».
3. Prueba la validación por la API, con la sesión del navegador o con `curl` y tu cookie: mandar `{"set":{"plan":"Premium"}}` a `PATCH /api/v1/contacts/{id}/attributes` responde `422 invalid_attribute_value` con `plan` en `errors`.
4. Abre la misma conversación en dos pestañas y cambia un atributo distinto en cada una: se guardan los dos.

## Paso 3 · Filtrar la bandeja

1. En la bandeja, **Filtrar** → **Agregar condición**: campo «Plan (contacto)», operador «es», valor «Pro». Agrega otra: «Prioridad» es «Alta» o «Urgente». **Aplicar**.
2. Arriba de la lista se ven dos chips. Solo aparecen las conversaciones de contactos Pro con prioridad alta o urgente (pon la prioridad de la de Ana en Alta para verla).
3. Copia la dirección y ábrela en otra pestaña: el mismo filtro. Quita un chip con su ✕: la lista cambia y la dirección también.

## Paso 4 · Guardar una vista

1. Con el filtro aplicado, **Guardar vista** → nombre «Pro urgentes». Como admin aparece **Compartir con toda la empresa**: márcalo.
2. En el menú aparece **Vistas de la empresa → Pro urgentes**. Ábrela desde otra pantalla: la bandeja aplica el filtro.
3. Cambia el filtro con la vista abierta: aparecen **Actualizar vista** y **Guardar como nueva**.
4. Entra con un agente (invítalo desde **Miembros**): ve la vista compartida, pero solo con las conversaciones de sus bandejas, y no puede renombrarla ni borrarla.

## Paso 5 · Contactos

1. Menú **Contactos** → **Filtrar**: «Plan» es «Pro», o «Canal» es WhatsApp. **Aplicar** y **Guardar vista** «Clientes Pro».
2. La vista aparece arriba de la lista, al lado de **Todos**.

## Paso 6 · Borrar y quitar opciones

1. En **Atributos**, edita «Plan» y quita «Pro»: dice que la opción todavía la usan algunos registros, con cuántos, y no la quita.
2. Borra «Plan»: la confirmación dice cuántos valores se borran. Confirma.
3. Abre la vista «Pro urgentes»: dice «Esta vista usa un atributo que ya no existe; esa condición se ignora.» y filtra solo por prioridad.

## Paso 7 · Obligatorio para resolver (spec 0053)

1. En **Atributos → Conversaciones**, crea «Motivo de cierre» (tipo Lista: Resuelto, Sin respuesta, Spam). Marca **Obligatorio para resolver**. Debajo aparecen las bandejas: deja todas sin marcar para que valga en todas, o marca solo «Soporte». Guarda: en la lista sale la etiqueta **Para resolver**.
2. Abre una conversación de esa bandeja con «Motivo de cierre» vacío y pulsa **Resolver**: aparece **Completa para resolver** con el campo. **Guardar y resolver** queda apagado hasta que elijas un valor. Elige «Resuelto» y pulsa: la conversación queda resuelta y el panel muestra el motivo.
3. Prueba lo mismo con el clic derecho de la fila y con la paleta (Ctrl+K → «Resolver»): sale el mismo aviso.
4. Selecciona dos conversaciones, una con el motivo y otra sin él, y usa **Resolver** en la barra de acciones en lote: una cambia y la otra dice «Faltan atributos obligatorios para resolverla».
5. Crea una regla que resuelva al recibir un mensaje: la regla etiqueta y lo demás, pero el paso **Resolver** queda en el historial con «faltan atributos obligatorios para resolver».
6. Si el contacto cierra la conversación desde el widget, se resuelve igual: la obligación es solo para el equipo y las reglas.
7. Desmarca **Obligatorio para resolver** o borra el atributo: **Resolver** vuelve a funcionar sin preguntar.

## Qué mirar si algo no se ve

- Los valores de un atributo borrado se quitan por tandas con el job `attributes.purge_values`. Mientras tanto, crear otro atributo con la misma clave dice que todavía se están quitando.
- Un cambio de atributos o de vistas compartidas llega a las otras pestañas abiertas en la bandeja por tiempo real (`attributes.changed`, `views.changed`). En otras pantallas se ve al recargar.
- Los valores nunca se escriben en los logs: pueden ser datos personales.
