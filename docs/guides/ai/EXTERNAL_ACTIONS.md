# Acciones externas del asistente de IA: cómo probarlo en local

> Estado en omni: spec 0064, tercera parte. Se crean en **Automatización e IA → Asistente y modelos → Acciones externas**.

Qué trae:

- **Consultas** (GET): el asistente pregunta algo a un sistema de tu empresa, como el estado de un pedido, y responde con lo que lee.
- **Acciones que cambian algo** (POST): agendar un turno, crear un reclamo. omni pregunta antes al cliente con **Sí** y **No**, y solo llama con su Sí. Si no responde en 15 minutos, no se hace.
- **Identidad verificada**: la dirección o el cuerpo pueden usar `{{contact.phone}}` o `{{contact.identifier}}`. Los pone omni desde el canal (WhatsApp, Telegram, Messenger, Instagram o el widget con HMAC), nunca la IA. El correo no cuenta, porque un remitente se puede falsificar. Una acción que necesita identidad no se ofrece donde no la hay.
- **Firma**: cada llamada lleva `X-Omni-Signature: t=<segundos>,v1=<hex>` con HMAC-SHA256 de `t.` y el cuerpo, más `X-Omni-Action` e `Idempotency-Key`. El secreto se muestra una sola vez al crear la acción o al pedir uno nuevo.
- **Campos que lee la IA**: elige las rutas del JSON (por ejemplo `order.status`). Lo demás de la respuesta no llega al modelo.
- **Límites**: 3 llamadas por turno, 3 s para conectar, 10 s en total, 256 KB de respuesta, sin redirecciones, 60 llamadas por minuto por empresa. Dos fallas en un turno pasan la conversación a las personas.
- **Seguridad de red**: solo HTTPS al puerto 443 y nunca a direcciones internas. Para probar en local, `AI_ACTIONS_ALLOW_PRIVATE_NETWORK=true` permite http y localhost.

## Paso 0 · Preparar

1. Sigue el [paso 0 de la guía del asistente](./ASSISTANT.md): `make ai-fake`, el asistente activo, un canal de prueba (`make whatsapp-fake`) y la regla **Atender con IA** para conversaciones nuevas.
2. Arranca el backend con `AI_ACTIONS_ALLOW_PRIVATE_NETWORK=true` (por ejemplo `AI_ACTIONS_ALLOW_PRIVATE_NETWORK=true make dev`). El proveedor falso también hace de sistema de la empresa en `http://localhost:9095/_company/...`.

El proveedor falso, como asistente: «pedido N» (o «pedidos N y M») consulta con la primera acción que no cambia nada; «turno» pide usar la primera que cambia algo.

## Paso 1 · Una consulta

1. **Automatización e IA → Asistente y modelos → Acciones externas → Nueva acción**.
   - **Nombre**: «Estado del pedido». **Cuándo usarla**: «Cuando el cliente pregunta por su pedido».
   - **Qué hace**: Consulta. **Dirección**: `http://localhost:9095/_company/orders/{{pedido}}`.
   - **Datos que pide al cliente**: **Agregar dato**, nombre `pedido`.
   - **Identidad del cliente**: Teléfono de WhatsApp (opcional, para ver que se manda en la URL si la usas).
2. **Guardar**: aparece **Secreto de firma** con un valor `omsec_...`. Cópialo si quieres comprobar la firma; no se vuelve a mostrar.
3. En **Probar** escribe `A-1` y **Probar**: sale **Estado: 200**, la respuesta y los campos. Toca `order.status` y `order.eta`, y **Guardar**. El campo `internal` ya no llega a la IA.
4. **Automatización e IA → Asistente y modelos → Asistente → Chat de prueba**: «¿Dónde está mi pedido A-7?». Debajo de la respuesta: **Acción externa: Estado del pedido · consultada**. Si la acción usa identidad, el chat de prueba no la ofrece.

## Paso 2 · En una conversación

1. Escribe como cliente:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550401","name":"Ana","text":"¿Cómo va mi pedido 77?"}'
   ```
2. El asistente responde «Según el sistema: …» con el estado. La línea de tiempo dice «El asistente de IA consultó «Estado del pedido»».

## Paso 3 · Una acción que cambia algo

1. **Nueva acción**: «Agendar turno», **Qué hace**: Cambia algo, **Dirección**: `http://localhost:9095/_company/appointments`, dato `cuando`. **Guardar**.
2. Como otro cliente (`"from":"5491155550402"`): «Quiero un turno el lunes». Llega «¿Confirmas que agende el turno: …?» con **Sí** y **No**.
3. Responde «Sí» (o `1`): llega la respuesta y la línea de tiempo dice «El asistente de IA usó «Agendar turno» con el Sí del cliente».
4. Repite con «No»: no se llama y la línea de tiempo dice «El cliente no confirmó la acción «Agendar turno»».

## Paso 4 · Cuando falla

1. Cambia la dirección de «Estado del pedido» a `http://localhost:9095/_company/nada/{{pedido}}` y **Guardar**.
2. Escribe como cliente «Mis pedidos 1 y 2»: fallan las dos llamadas y la conversación pasa a las personas con «fallaron dos consultas a tus sistemas».
3. En la lista, **Última llamada** muestra el estado en rojo.

## Comprobar la firma en tu sistema

```text
firma = HMAC-SHA256(secreto, t + "." + cuerpo)   // en hexadecimal
```

Compara con `v1` del encabezado y rechaza si `t` tiene más de 5 minutos. Usa `Idempotency-Key` para no hacer dos veces lo mismo si la misma llamada llega de nuevo.
