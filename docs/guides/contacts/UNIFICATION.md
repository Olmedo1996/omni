# Unificación de contactos: cómo probarlo en local

> Estado en omni: spec 0065. La unión automática empieza apagada: sin tocar el ajuste, omni solo avisa.

Qué trae:

- **Teléfonos equivalentes**: un móvil argentino escrito con 15 (`+54 11 15 2233-4455`) y como lo escribe WhatsApp (`+5491122334455`) son el mismo teléfono. Lo mismo el noveno dígito de Brasil y el `521` de México. Un mensaje de WhatsApp llega al contacto que ya tenía ese número en cualquiera de sus formas, y el formulario no deja crear otro.
- **Datos probados**: el teléfono desde el que escribe alguien por WhatsApp, y el email y teléfono que tu sitio firma en el chat web (`claimsHash`), quedan marcados como probados.
- **Posibles duplicados** (Contactos → Posibles duplicados, para quien puede unir contactos): pares de contactos con el mismo teléfono o email, con **Revisar y unir** y **No son la misma persona**. Nunca por nombre.
- **Aviso en la ficha**: «Puede ser la misma persona que …» con los mismos dos botones.
- **Conversaciones por canal** en la ficha: pestañas **Todas**, **WhatsApp**, **Correo**, **Chat web**… con su cantidad.
- **Unión automática** (opcional, la activa un admin): une sola dos contactos solo si los dos probaron el mismo dato. Queda el más antiguo; si tienen otro dato distinto (dos nombres, dos emails), espera a una persona. Hasta 50 por hora. Se deshace durante 7 días como cualquier unión.

## Paso 0 · Preparar

1. `make dev` (aplica la migración nueva) y entra con `dev@omni.local` (admin de la empresa demo).
2. Para WhatsApp sin Meta: `make whatsapp-fake` (guía de WhatsApp, paso 0).
3. Para el chat web: crea una bandeja de chat web y copia su secreto de identidad (guía `docs/guides/webchat/`).

## Paso 1 · El mismo móvil escrito de dos formas

1. **Contactos** → **Nuevo contacto**: «Ana» con teléfono `+54 11 15 2233-4455`.
2. Crea otro con teléfono `+5491122334455`: dice «Ya hay otro contacto con ese email o teléfono.» y ofrece unirlos.
3. Desde el WhatsApp falso escribe desde `5491122334455`: el mensaje llega a la ficha de «Ana», no crea un contacto nuevo.

## Paso 2 · Un posible duplicado

1. En una página con el widget, identifica a un usuario con el mismo teléfono y otro email:
   ```js
   Omni.setUser({ identifier: 'user-1', identifierHash: '<hmac de user-1>', email: 'ana@example.com', phone: '+5491122334455' });
   ```
2. El usuario del sitio queda como otro contacto (el teléfono lo tiene «Ana»). En **Contactos → Posibles duplicados** aparece el par: «Mismo teléfono: +5491122334455 · Lo dio en el chat web».
3. Abre la ficha de cualquiera de los dos: arriba dice «Puede ser la misma persona que …».
4. **No son la misma persona**: el par sale de la lista y no vuelve aunque el dato choque de nuevo.

## Paso 3 · Unión automática

1. En **Contactos → Posibles duplicados** marca **Unir solos los contactos con datos probados**.
2. Calcula la firma de los datos del usuario en tu servidor: HMAC-SHA256 con el mismo secreto de `identifier + "\n" + email + "\n" + phone`, en hex.
   ```sh
   node -e "console.log(require('crypto').createHmac('sha256', process.argv[1]).update('user-2\nana2@example.com\n+5491122334455').digest('hex'))" '<secreto>'
   ```
3. Identifica `user-2` con ese email, el teléfono y `claimsHash: '<firma>'`. Como «Ana» probó el teléfono por WhatsApp y tu sitio lo firmó, en unos segundos queda un solo contacto: «Ana», con el email del sitio.
4. El historial de «Ana» dice «Omni lo unió solo con …: tenían el mismo dato probado». **Deshacer** los separa y el par queda como «No son la misma persona».
5. Sin `claimsHash` (o con una firma mala) el teléfono no cuenta como probado: solo aparece el par en la lista.

## Paso 4 · Conversaciones por canal

1. Abre la ficha de «Ana» después del paso 3: la sección **Conversaciones** tiene **Todas**, **WhatsApp** y **Chat web**, cada una con su cantidad.
2. Elige **Chat web**: solo queda la conversación que empezó en tu sitio. Cada una abre la conversación en la bandeja.
3. Un agente solo cuenta y ve las conversaciones de las bandejas en las que está.

## Para revisar

- Un agente no ve **Posibles duplicados** ni puede descartar pares (`403`).
- Quien no tiene `tenant.update` ve el ajuste pero no puede cambiarlo.
- Por API: `GET /api/v1/contacts/duplicates`, `GET /api/v1/contacts/{id}/duplicates`, `POST /api/v1/contacts/duplicates/{id}/dismiss` (`409 duplicate_closed` la segunda vez), `GET/PUT /api/v1/contacts/settings`.
