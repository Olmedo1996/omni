# Datos sensibles: cómo probarlo en local

> Estado en omni: spec 0066, primera entrega. Tarjetas viene encendida en todas las empresas; lo demás lo enciende un admin.

Qué trae:

- **Ocultar antes de guardar**: omni tapa los datos sensibles de un mensaje antes de guardarlo. El original no llega a la base, ni a la búsqueda, ni a la vista previa de la lista, ni a la IA, ni a los webhooks de salida.
- **Reglas de omni**: tarjetas (deja los 4 últimos), contraseñas y códigos (después de «contraseña:», «clave:», «PIN:», «CVV:»…), CUIT y CUIL, CBU y CVU, CPF de Brasil. Las tres últimas comprueban el dígito verificador, así que casi no tapan de más.
- **Reglas propias**: hasta 10 expresiones regulares (RE2) con un nombre, con **Probar** antes de guardar.
- **También lo del equipo**: lo que manda un agente, una nota, una respuesta de la IA o de una regla se tapa al guardar, y el cliente lo recibe tapado. El panel avisa «omni ocultó datos antes de enviarlo».
- **También lo que lee la IA**: la transcripción de un audio, la lectura de una imagen, lo que se le pregunta al copiloto, el borrador que se le pide mejorar y las memorias del contacto.
- **La marca**: el mensaje dice «Datos ocultos: tarjeta» con un candado.

- **Ocultar a mano**: en un mensaje ya guardado, **Ocultar datos** tapa la parte del texto que elijas (o todo) y borra los archivos que marques. Se van también sus versiones anteriores, el HTML del correo y el texto que guardó el recibo del canal. Lo hacen admins y supervisores; un rol propio puede tener el permiso.

Lo que no hace todavía: revisar el historial con las reglas nuevas. Lo que ya está guardado no cambia hasta que alguien lo oculta a mano.

## Paso 0 · Preparar

1. `make dev` (aplica la migración nueva) y entra con `dev@omni.local` (admin de la empresa demo).
2. Para recibir mensajes sin un proveedor real usa el simulador (guía de canales) o `make whatsapp-fake`.

## Paso 1 · Una tarjeta que escribe el cliente

1. Desde el simulador o el WhatsApp falso escribe `mi tarjeta 4509 9535 6623 3704`.
2. En la bandeja el mensaje dice `mi tarjeta **** **** **** 3704` y, bajo la hora, «Datos ocultos: tarjeta».
3. **Buscar** `4509`: no encuentra el mensaje. La vista previa de la lista también lo muestra tapado.

## Paso 2 · Encender reglas y probarlas

1. **Ajustes → Empresa → Datos sensibles** (solo admins).
2. Marca **CUIT y CUIL** y **Contraseñas y códigos**.
3. **Agregar regla**: nombre `Pedido`, expresión `PED-\d{6}`.
4. En **Probar** escribe `CUIT 20-12345678-6, pedido PED-123456, clave: Hola123` y pulsa **Probar**: queda `CUIT **-********-*, pedido **********, clave: ********`. No se guarda nada.
5. **Guardar**. Una expresión que no compila, o que coincide con el texto vacío (`a*`), marca el error en su regla y no se guarda.

## Paso 3 · Lo que manda el equipo

1. Responde en una conversación `tu pedido PED-123456`.
2. El mensaje queda `tu pedido **********`, el aviso dice «omni ocultó datos antes de enviarlo: Pedido» y el cliente lo recibe así.

## Paso 4 · Ocultar a mano

1. En una conversación, pasa el mouse por un mensaje del cliente y pulsa el ícono del ojo tachado (**Ocultar datos**).
2. En el texto, selecciona lo que quieras tapar y pulsa **Ocultar lo seleccionado**, o marca **Todo el texto**. Si el mensaje tiene archivos, márcalos para borrarlos.
3. **Así quedará** muestra el resultado. Pulsa **Ocultar**: el mensaje queda con `****` y la marca dice «Datos ocultos: ocultado a mano».
4. Si el mensaje estaba editado, **editado** ya no muestra versiones anteriores.
5. Un agente no ve el ícono; con **Ajustes → Roles** puedes darle el permiso «Ocultar datos de un mensaje a mano».

## Paso 5 · Revisar el historial

1. Con solo **Tarjetas** encendida, escribe desde el simulador `pedido PED-654321 y clave: abc123`. Queda guardado tal cual.
2. En **Datos sensibles** enciende **Contraseñas y códigos**, agrega la regla `Pedido` (`PED-\d{6}`) y **Guardar**.
3. Abajo, en **Revisar el historial**, pulsa **Revisar el historial** y confirma con **Revisar**.
4. La sección muestra la etapa (mensajes, registros de llegada, textos leídos de archivos) y cuántos registros lleva. Al terminar dice en cuántos mensajes ocultó datos.
5. El mensaje del paso 1 queda `pedido ********** y clave: ********` en la bandeja, en la vista previa de la lista y en la búsqueda.
6. Mientras una revisión corre, el botón queda desactivado; por API, otra da `409 review_running`.

## Paso 6 · Retención

1. En **Datos sensibles**, abajo, en **Retención**, marca **Borrar las conversaciones resueltas hace más de** y deja
   `365` días. Escribe `legal` en **Etiqueta que conserva**.
2. Pulsa **Ver cuánto se borraría**: dice cuántas conversaciones y archivos se borrarían hoy, sin borrar nada.
3. Pulsa **Guardar retención**. Como borra más que antes, pide confirmación; confirma con **Guardar y borrar**.
4. Para verlo sin esperar un año, en una base de prueba resuelve una conversación y pon su cierre viejo:
   `UPDATE conversations SET resolved_at = now() - interval '400 days' WHERE id = '<id>';`
   Reinicia el worker (el pase corre al arrancar y luego cada 24 h). La conversación desaparece; una con la etiqueta
   `legal` queda.
5. Con **Borrar los archivos de más de** en `7` días, un mensaje viejo con archivos conserva su texto y su marca dice
   «Datos ocultos: archivos borrados por la retención».
6. La sección muestra la fecha del último pase y cuánto borró. Si pones `3` días en archivos, **Guardar retención** queda
   desactivado (mínimo 7).

## Para revisar

- Un agente o un supervisor no ven **Datos sensibles** y la API les responde `403`.
- El registro de auditoría muestra `privacy.settings_changed` con qué reglas cambiaron, nunca las expresiones.
- Por API: `GET/PUT /api/v1/privacy/settings` (`409 version_conflict` con una versión vieja) y `POST /api/v1/privacy/test`.
- Un número que empieza con `+` (un teléfono) nunca se toma por tarjeta.
- El registro de auditoría muestra `messages.redacted` con el mensaje y cuántos archivos se borraron.
- Por API: `POST /api/v1/conversations/{id}/messages/{message_id}/redact` con `{"ranges":[{"start":0,"end":4}]}`, `{"all_text":true}` o `{"attachment_ids":[...]}` (`422 invalid_range`, `422 file_not_in_message`, `403` sin el permiso).
- El registro de auditoría muestra `privacy.history_review_started` y `privacy.history_review_finished` (con cuántos mensajes y registros cambiaron).
- Por API: `POST /api/v1/privacy/history-review` (`202`, `409 review_running`) y `GET /api/v1/privacy/history-review` para ver el avance.
- El registro de auditoría muestra `privacy.retention_changed` (días y etiqueta antes y después) y `privacy.retention_ran` (actor Sistema, cuánto borró).
- Por API: `GET/PUT /api/v1/privacy/retention` (`422 out_of_range`, `422 invalid_tag`, `409 version_conflict`) y `POST /api/v1/privacy/retention/preview`.
