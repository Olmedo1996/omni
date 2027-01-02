# Chatwoot y los archivos que se envían a Instagram

Investigación para la spec [0074](../../specs/0074-instagram-files/spec.md). Chatwoot v4.21.0, solo
código fuera de `enterprise/`.

## Cómo lo hace Chatwoot

- `Instagram::BaseSendService#send_attachments` manda cada adjunto como un mensaje aparte con
  `attachment: { type, payload: { url: attachment.download_url } }` y después el texto.
- `Attachment#download_url` es `file.blob.url` de ActiveStorage: con S3 un enlace prefirmado del
  bucket; con el disco local, una URL de Rails firmada. Meta descarga el archivo desde ahí.
- El tipo sale de `attachment.file_type` (imagen, audio, vídeo o archivo) sin mirar si Instagram
  lo toma.

## Problemas que evitamos

- **El bucket tiene que ser público para Meta.** Si el bucket vive en una red interna (MinIO en el
  mismo servidor, lo normal en una instalación propia), el enlace prefirmado apunta a una dirección
  a la que Meta no llega y el envío falla. Omni sirve el archivo desde su propia dirección pública,
  la misma que ya usa el webhook, y nunca redirige al bucket.
- **Errores silenciosos.** `perform_reply` atrapa cualquier error y solo lo manda al rastreador: el
  agente ve el mensaje como enviado aunque Instagram no recibió nada. En omni un fallo deja el
  mensaje «No se pudo entregar» con el motivo («Instagram no pudo descargar el archivo»).
- **Tipos que Instagram rechaza.** Chatwoot manda un GIF o un DOCX y Meta lo rechaza. Omni revisa
  el tipo y el tamaño antes de enviar (JPG y PNG hasta 8 MB; audio, vídeo y PDF hasta 25 MB) y
  avisa al agente sin mandar nada.
- **Reintentos que duplican.** Si falla el texto después de los archivos, Chatwoot vuelve a mandar
  todo. Omni marca cada archivo enviado y un reintento solo manda lo que falta (spec 0029).

## Qué tomamos

- Un mensaje por archivo, primero los archivos y después el texto.
- El enlace dura poco: se crea en cada intento de envío.
