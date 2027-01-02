# Llamadas de WhatsApp: probar en local y activar con Meta

> Coste: la llamada que hace el cliente es **gratis** en Meta; la que hace la empresa la cobra Meta por minuto. Tiempo: 10 minutos con el Meta falso.
> Estado en omni: [spec 0069](../../../specs/0069-whatsapp-calls/spec.md), partes 1 (llamadas entrantes), 2 (llamar al cliente) y 3 (grabar y transcribir). Usa la bandeja de WhatsApp de la [guía de WhatsApp](WHATSAPP_CLOUD_API.md); no hace falta otra configuración del servidor.
> Fuente de verdad: la documentación de llamadas de WhatsApp Cloud de Meta (consulta del 2026-12-30, resumida en [la investigación](../../research/chatwoot-voice-calls.md)).

Cuando un cliente llama al WhatsApp de una bandeja con llamadas activadas, suena en el panel de los agentes de esa bandeja que tienen **Recibir llamadas** encendido y el panel abierto. El primero que atiende se queda con la llamada y con la conversación si estaba en la cola. El audio va directo entre el navegador del agente y Meta: omni solo pasa la negociación de la llamada, nunca la voz.

## Cómo suena

- Suena a la vez a todos los miembros de la bandeja que tienen **Recibir llamadas** encendido, están en línea (con la bandeja abierta en alguna pestaña en los últimos 90 segundos) y no están en otra llamada.
- La ventana de llamada aparece abajo a la derecha en cualquier página del panel, con **Atender** y **Rechazar**. Si todos rechazan o nadie atiende, la llamada queda **perdida**.
- Si la bandeja tiene un mensaje para llamadas perdidas, omni se lo manda al cliente por WhatsApp.
- El hilo de la conversación muestra «El cliente llamó por WhatsApp» y cómo terminó: quién atendió y cuánto duró, o por qué se perdió.
- **Llamadas** en la barra lateral lista todas las llamadas de las bandejas que ves, con filtro de perdidas y atendidas.

## Paso 0 · Probar sin Meta (Meta falso con un celular de prueba)

El Meta falso sirve una página que hace de celular del cliente: llama con el micrófono de tu computadora, así puedes hablar de verdad entre dos pestañas de la misma máquina.

1. Arma la bandeja de WhatsApp con el Meta falso siguiendo el [Paso 0 de la guía de WhatsApp](WHATSAPP_CLOUD_API.md#paso-0--probar-sin-cuenta-de-meta-meta-falso), pasos 1 a 4 (incluido registrar el webhook con `/_fake/webhook`).
2. En omni, **Ajustes → Bandejas → tu bandeja de WhatsApp → Llamadas**: marca **Recibir llamadas de WhatsApp en esta bandeja**, escribe si quieres un mensaje para las llamadas perdidas y pulsa **Guardar**. omni activa las llamadas en el número (el Meta falso lo acepta).
3. En tu menú de usuario (abajo a la izquierda), enciende **Recibir llamadas**.
4. Deja abierta la **Bandeja de entrada** en esa pestaña (así cuentas como en línea).
5. En otra pestaña abre **http://127.0.0.1:9099/phone**, deja o cambia el número y el nombre del cliente y pulsa **Llamar**. El navegador pide el micrófono: permítelo.
6. En omni suena la ventana de llamada. Pulsa **Atender** y permite el micrófono. Ya hablan las dos pestañas (usa auriculares para que no se acople el sonido).
7. Prueba **Silenciar**, **Abrir conversación** y **Colgar**, o pulsa **Cortar** en el celular de prueba: la ventana avisa «La llamada terminó.» y el hilo muestra la duración.

Sin micrófono también sirve, con una oferta de prueba que no lleva audio:

```bash
curl -X POST localhost:9099/_fake/call -d '{"from":"5491155550000","name":"Beto"}'   # suena; devuelve el id de la llamada
curl localhost:9099/_fake/call/<id>                                                    # qué hizo omni: atendió, rechazó o colgó
curl -X POST localhost:9099/_fake/call/<id>/hangup                                     # el cliente cuelga
```

Para ver una llamada **perdida**: llama y pulsa **Rechazar**, o no atiendas durante 90 segundos. Con **Solo en el horario de atención de la bandeja** marcado y la bandeja cerrada a esa hora, la llamada se pierde con «Fuera de horario».

## Paso 0b · Llamar al cliente desde omni (Meta falso)

WhatsApp solo deja que la empresa llame a un cliente que dio permiso. omni lo pide por ti y espera la respuesta.

1. Con la bandeja del Paso 0 lista, que el cliente escriba primero (así se abre la ventana de 24 horas): en el celular de prueba no hay chat, así que manda un mensaje con `curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","text":"hola"}'` (como en la guía de WhatsApp).
2. Abre **http://127.0.0.1:9099/phone** con el mismo número (`5491155550000`). Déjalo abierto.
3. En omni abre la conversación de ese cliente. Arriba aparece **Pedir permiso para llamar**. Púlsalo: el hilo dice «Pediste permiso para llamar al cliente» y el botón cambia a «Esperando que el cliente acepte las llamadas».
4. En el celular de prueba aparece «La empresa pide permiso para llamarte». Pulsa **Permitir** (marca **Siempre** para un permiso que no vence). En omni el hilo dice «El cliente permitió las llamadas…» y aparece **Llamar**.
5. Pulsa **Llamar** (o **Alt+L**) y permite el micrófono. La ventana de llamada dice «Llamando por WhatsApp» con **Cancelar llamada**.
6. En el celular de prueba aparece «Te llama la empresa»: pulsa **Atender** y permite el micrófono. En omni la ventana pasa a «En llamada» con el tiempo, **Silenciar**, **Teclado** y **Colgar**. Usa auriculares.
7. Pulsa **Teclado** y marca números: es lo que usa un cliente para un menú de opciones. Cuelga desde omni o desde el celular.
8. Prueba también: **Rechazar** en el celular (el hilo dice «El cliente rechazó la llamada»), no atender durante 90 segundos («El cliente no atendió la llamada») o **Cancelar llamada** en omni antes de que atienda.

Pedir permiso de nuevo antes de 24 horas dice «Ya le pedimos permiso hoy». En la pestaña **Llamadas** de la bandeja puedes cambiar el texto de la solicitud y marcar **Pedir permiso para devolver la llamada cuando el cliente llama**.

## Paso 0c · Grabar y transcribir (Meta falso)

La grabación la hace el navegador de quien atiende: mezcla tu micrófono con la voz del cliente y la manda a omni en partes mientras dura la llamada. Al colgar, el audio queda como nota en la conversación.

1. omni necesita guardar archivos: el almacenamiento de la [guía de adjuntos](../attachments/README.md) tiene que estar andando (con `make dev` ya lo está).
2. En la pestaña **Llamadas** de la bandeja marca **Grabar las llamadas atendidas** y guarda. Para la transcripción marca también **Transcribir las grabaciones con IA**: necesita la IA activada con un modelo de transcripción (**Automatización e IA → Asistente y modelos**, como en la [guía de IA](../ai/README.md)).
3. Llama desde el celular de prueba (Paso 0) o llama al cliente (Paso 0b) y atiende. La ventana muestra **Grabando** con un punto rojo.
4. Habla unos segundos y cuelga. En la conversación aparece una nota de «Llamadas» con el audio `llamada-AAAA-MM-DD-HHMM.weba` (o `.ogg` en Firefox). Reprodúcelo: se oyen las dos voces.
5. Con la transcripción marcada, el texto aparece junto al audio unos segundos después, como en las notas de voz.
6. Prueba cerrar la pestaña de omni en medio de una llamada grabada y cortar desde el celular: unos 2 minutos después de colgar, la nota aparece igual con lo que se grabó hasta ahí.

Avisa al cliente que la llamada se graba (por ejemplo en el mensaje de bienvenida): según el país, puede ser obligatorio.

## Paso 1 · Activar con Meta real

1. La bandeja de WhatsApp tiene que estar conectada a Cloud API (guía de WhatsApp, pasos 1 a 3).
2. En la app de Meta, **WhatsApp → Configuración → Webhooks**, suscríbete también al campo **`calls`** (además de `messages`). Sin eso Meta no avisa las llamadas.
3. Meta pide que el número tenga un límite de mensajes de **al menos 2.000 destinatarios por día**. ⚠️ Verifica el requisito vigente en la documentación de Meta.
4. En omni, pestaña **Llamadas** de la bandeja: marca **Recibir llamadas de WhatsApp en esta bandeja** y guarda. omni enciende las llamadas en el número (`calling.status: ENABLED`). Si Meta lo rechaza, la pestaña dice «WhatsApp no aceptó el cambio».
5. Cada agente enciende **Recibir llamadas** en su menú. Desde tu celular personal llama al número de la empresa por WhatsApp.

Para llamar a clientes con Meta real no hace falta otro ajuste: el cliente tiene que haber escrito en las últimas 24 horas para poder pedirle permiso, y Meta deja pedirlo una vez por día y dos por semana. Si el cliente no atiende cuatro llamadas seguidas, Meta le quita el permiso y hay que pedirlo de nuevo.

Con **Solo en el horario de atención de la bandeja**, omni también le pasa el horario a Meta, que muestra al cliente cuándo puede llamar. Meta avisa que ese cambio puede tardar hasta 7 días en verse en algunos celulares; omni igual no hace sonar llamadas fuera de horario.

## Qué todavía no hace

- Pedir permiso fuera de la ventana de 24 horas (Meta exige una plantilla aprobada para eso).
- Avisos por correo o push de llamadas perdidas.

## Problemas comunes

| Lo que ves | Qué revisar |
|---|---|
| No suena | **Recibir llamadas** encendido en tu menú, la bandeja abierta en alguna pestaña, que seas miembro de la bandeja y que la pestaña **Llamadas** de la bandeja esté activada. |
| «Permite el uso del micrófono…» | El navegador bloqueó el micrófono para omni: permítelo en el candado de la barra de direcciones. El panel tiene que abrirse en `https` o en `localhost`. |
| «Otra persona atendió la llamada.» | Un compañero atendió primero. Es lo esperado. |
| «Ya estás en otra llamada.» | Cuelga la llamada en curso. Si el panel se cerró en medio de una llamada, omni la termina sola en un par de minutos. |
| No aparece **Grabando** | La bandeja tiene que tener **Grabar las llamadas atendidas** marcado *antes* de atender, y omni el almacenamiento de adjuntos configurado. «Este navegador no puede grabar la llamada.» aparece en navegadores sin `MediaRecorder` (Safari viejo): usa Chrome, Edge o Firefox. |
| La nota con el audio no aparece | Espera 2 minutos después de colgar si se cerró la pestaña. Si el audio pasa el tamaño máximo de adjuntos, la grabación queda como fallida y no se agrega. |
| «El cliente todavía no permite que lo llames» | El permiso venció (dura 7 días si no marcó «Siempre») o Meta lo quitó tras cuatro llamadas sin atender. Pídelo de nuevo. |
| No aparece **Pedir permiso para llamar** | Ya se pidió en las últimas 24 horas, la bandeja no tiene las llamadas activadas o la conversación está resuelta. |
| Se atiende pero no se oye | Red que bloquea WebRTC (algunas VPN o redes de empresa). Prueba en otra red. |
