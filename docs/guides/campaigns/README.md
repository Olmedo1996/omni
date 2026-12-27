# Campañas de WhatsApp (spec 0059, parte 1)

Una campaña envía una plantilla aprobada de WhatsApp a un grupo de contactos, al ritmo que elijas, y te muestra quién la recibió, la leyó y respondió. La respuesta del cliente cae en su conversación de siempre, así que el equipo la atiende como cualquier otra.

## Qué hay

- **Campañas** (menú lateral, icono de megáfono): lista, asistente en tres pasos (mensaje, audiencia, envío), programación ahora o para una fecha, pausa, continuar, cancelar e informe.
- **Consentimiento de marketing** en la ficha del contacto: Sin respuesta, Aceptó o Se dio de baja, con historial (quién, cuándo y cómo).
- **Ajustes → Canales → Bajas y altas**: las palabras con las que el cliente se da de baja (BAJA, STOP, CANCELAR, UNSUBSCRIBE) o vuelve (ALTA, START) y una respuesta opcional a cada una.
- Permisos: `campaigns.manage` (administradores) escribe, programa y cancela; `campaigns.read` (administradores y supervisores) ve las campañas y su informe. Los dos se pueden dar a un rol personalizado.

## Cómo envía

1. Al empezar, la audiencia se **congela**: cada contacto del filtro queda como destinatario, o como «no se envió» con su motivo (bloqueado, sin teléfono, dado de baja, sin consentimiento).
2. Cada minuto sale un lote de *mensajes por minuto*. Justo antes de enviar a cada uno se vuelve a mirar el contacto: si se dio de baja entretanto, no recibe nada.
3. Cada mensaje lleva un identificador de la campaña y el contacto: un reintento encuentra el mensaje ya enviado y nunca manda dos.
4. Diez fallos seguidos pausan la campaña sola; la bandeja archivada también.
5. Un contacto importado con su teléfono que nunca escribió por WhatsApp recibe la plantilla en ese número.

## Probar en local con el Meta falso

1. Sigue el **Paso 0** de [la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md#paso-0--probar-sin-cuenta-de-meta-meta-falso): `.env`, `make whatsapp-fake`, `make dev`, la bandeja y el webhook registrado.
2. **Contactos → Nuevo**: crea dos contactos con teléfono, por ejemplo `+5491155550001` y `+5491155550002`. En la ficha del primero, **Consentimiento de marketing → Marcar que aceptó**.
3. **Campañas → Nueva campaña**:
   - Paso 1: nombre «Pedidos listos», bandeja de WhatsApp, plantilla `order_ready · es`. Variable 1: *Nombre (primera palabra)*; variable 2: *Texto fijo* `A-1`. Abajo ves cómo queda.
   - Paso 2: deja todos los contactos, o filtra como en la lista de contactos.
   - Paso 3: «Solo quienes aceptaron». El alcance dice **1 la recibirá**; con «Todos menos quienes se dieron de baja» sube a 2.
4. **Guardar borrador → Programar → Enviar ahora**. En unos segundos el informe dice Enviados 1, y `curl localhost:9099/_fake/sent` muestra la plantilla con `{"1":"…","2":"A-1"}`.
5. El cliente responde: `curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"Ana","text":"Gracias"}'`. El informe cuenta **Respondieron 1** y la conversación muestra la plantilla como «Campaña: Pedidos listos».
6. Baja por palabra: `curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"Ana","text":"¡Baja!"}'`. La ficha del contacto pasa a «Se dio de baja» con «por palabra clave» en el historial. Si escribiste una respuesta en **Bajas y altas**, se la manda.
7. Prueba **Pausar**, **Seguir** y **Cancelar** con una campaña programada para mañana.

## Qué queda para la parte 2

- Campañas por correo con enlace de baja firmado y la cabecera `List-Unsubscribe`.
- Variables con atributos personalizados desde el asistente (la API ya acepta `attr.<clave>`).
