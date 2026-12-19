# Avisos, app instalable e icono del canal: cómo probarlo en local

> Estado en omni: spec 0030. Sin flag. El push del navegador necesita el par VAPID; sin él, el resto funciona igual.

Qué trae:

- **Campana** en el pie de la barra lateral, con el número de avisos sin leer (también en el título de la pestaña). Abre el **centro de avisos**: pestañas «Sin leer» y «Todas», marcar uno o todos como leídos, y un clic lleva a la conversación. Atajo: `g` y luego `n`.
- **Tipos de aviso**: me asignan una conversación, mensaje nuevo en mis conversaciones, conversación nueva sin asignar en mis bandejas, me mencionan en una nota. Un aviso por conversación: los mensajes se acumulan («3 mensajes nuevos»).
- **Por dónde**: panel (la campana), correo (solo si el aviso sigue sin leer 5 minutos, uno por tanda) y push del navegador. Cada persona lo elige en **Ajustes → Avisos**, junto con el sonido.
- **Menciones**: en una nota interna, `@` abre la lista de personas de la bandeja y los administradores.
- **Icono del canal** en cada fila de la bandeja (WhatsApp, Telegram, chat web…), con el nombre de la bandeja al pasar el ratón.
- **App instalable** en el móvil o el escritorio (PWA), con aviso cuando hay una versión nueva.

## Paso 0 · Preparar

1. `make dev` como siempre y entra con `dev@omni.local`.
2. Para ver los correos sin esperar 5 minutos, pon en tu `.env` `NOTIFY_EMAIL_DELAY=10s` y reinicia el backend. Los correos llegan a Mailpit: http://localhost:8025.
3. Para el push del navegador (opcional), genera el par y cópialo al `.env`:
   ```bash
   go run ./cmd/omni config secrets | grep VAPID
   ```
   Pega `VAPID_PUBLIC_KEY` y `VAPID_PRIVATE_KEY` y reinicia el backend. Con Chrome real no hace falta `PUSH_ALLOW_ANY_ENDPOINT`: esa variable es solo para las pruebas automáticas con el servicio push falso.
4. Necesitas una conversación y una segunda persona. Lo más rápido: sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y, en **Ajustes → Miembros**, invita a un agente (el enlace llega a Mailpit). Ábrelo en una ventana de incógnito o en otro navegador y añádelo como miembro de la bandeja.

## Paso 1 · Asignación y campana

1. Con el agente en la bandeja y `dev@omni.local` en otra ventana, haz que el cliente escriba:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","text":"Hola"}'
   ```
   El agente no recibe aviso: «conversación nueva sin asignar» viene apagado por defecto.
2. Como administrador, abre la conversación, **Asignar → (el agente)**. En la ventana del agente la campana pasa a **1** al instante, sin recargar.
3. El agente abre la campana: «Te asignaron esta conversación». Clic: entra en la conversación y la campana vuelve a 0.
4. Con el agente en otra pantalla (por ejemplo, Ajustes), el cliente escribe dos veces más. La campana vuelve a **1**, no a 2: es un solo aviso para esa conversación, que dice cuántos mensajes nuevos hay.

## Paso 2 · Preferencias y sonido

1. El agente va a **Ajustes → Avisos** y desmarca **Mensaje nuevo en mis conversaciones** en la columna **Panel**. Guarda.
2. El cliente escribe otra vez: la campana no cambia.
3. **Sonido**: elige «Mis conversaciones» y pulsa **Probar sonido**. Con la pestaña en segundo plano, un aviso nuevo suena; con la pestaña a la vista no suena, salvo que marques «Sonar aunque la pestaña esté a la vista».

## Paso 3 · Correo diferido

1. Con `NOTIFY_EMAIL_DELAY=10s`, asigna otra conversación al agente y no la abras.
2. A los 10 segundos llega a Mailpit un correo con el número de la conversación, el contacto y el motivo. Nunca lleva el texto del mensaje.
3. Repite abriendo la conversación antes de los 10 segundos: no llega correo.

El correo solo sale si la persona tiene el correo verificado; si no, **Ajustes → Avisos** lo dice con un enlace al perfil.

## Paso 4 · Push del navegador

1. Con el par VAPID del paso 0, en **Ajustes → Avisos → Avisos en este navegador**, pulsa **Activar avisos en este navegador** y acepta el permiso de Chrome.
2. Cambia a otra pestaña o minimiza la ventana y asigna una conversación al agente: aparece la notificación del sistema. Al pulsarla, Omni se abre en esa conversación.
3. Con la pestaña de Omni a la vista no aparece la notificación del sistema (ya ves la campana).
4. **Desactivar en este navegador** la quita solo de este navegador.

Sin el par VAPID, la sección dice que el servidor no tiene configurados los avisos push.

## Paso 5 · Menciones

1. Como administrador, en una conversación cambia el composer a **Nota** y escribe `@`. Aparece la lista de personas que pueden verla (miembros de la bandeja y administradores), menos tú.
2. Elige con las flechas y `Enter` (o el ratón), termina la nota y envía. En el hilo el nombre se ve resaltado.
3. El mencionado recibe «(tu nombre) te mencionó», aunque la conversación no sea suya. Un mensaje al cliente no admite menciones.

## Paso 6 · Icono del canal

En la bandeja, cada fila muestra un círculo de color con el canal: verde WhatsApp, azul Telegram, chat web con el color del tema. Pasa el ratón para ver el nombre de la bandeja.

## Paso 7 · Instalar Omni

**Escritorio (Chrome o Edge)**: abre http://localhost:5173. En el menú de usuario (pie de la barra lateral) aparece **Instalar Omni**; también el icono de instalar en la barra de direcciones. Al instalarla se abre en su propia ventana.

**Android (Chrome)**: necesitas HTTPS o `localhost`. Desde el móvil, lo más simple es probarlo en el despliegue con dominio (guía de [self-hosting](../self-hosting/README.md)) o con un túnel HTTPS a tu Vite. Chrome ofrece **Instalar app** en su menú.

**iPhone o iPad (Safari)**: Safari no ofrece un botón. El menú de usuario muestra «Instalar Omni en este dispositivo» con los pasos: **Compartir → Añadir a pantalla de inicio**. El push en iPhone solo funciona con Omni instalado así (iOS 16.4 o posterior).

**Versión nueva**: tras un despliegue con cambios, las pestañas abiertas muestran «Hay una versión nueva de Omni.» con **Recargar**. Con `make dev` no aparece, porque el service worker de desarrollo no cambia de versión; cada compilación de producción le pone la suya.

Sin conexión, la app instalada muestra una página que dice que no hay conexión en lugar del error del navegador.

## Qué queda para después

Ver los «No objetivos» de la spec 0030 (§2): avisos de SLA y de automatizaciones (llegan con sus specs), posponer un aviso, resumen diario por correo, menciones de equipos y apps móviles nativas.
