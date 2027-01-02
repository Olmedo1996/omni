# 0074 · Archivos a Instagram

**Estado:** Approved · **Módulo dueño:** attachments, channels/meta · **Fecha:** 2027-01-02

## 1. Problema
La spec 0051 dejó a Instagram sin archivos salientes: la API de Instagram con inicio de sesión de
Instagram solo los toma por un enlace público, y omni no daba uno. Un agente no podía mandar un
catálogo en PDF ni una foto del producto por Instagram. Era el último punto del roadmap que Diego
pidió seguir (2027-01-02). La [investigación](../../docs/research/chatwoot-instagram-files.md)
resume cómo lo hace Chatwoot y sus fallas.

## 2. Objetivos / No objetivos
**Objetivos**
1. Enviar a Instagram fotos JPG y PNG (hasta 8 MB), audio AAC, M4A y WAV, vídeo MP4, MOV, OGG y
   WebM, y PDF (hasta 25 MB), un mensaje por archivo y el texto después.
2. Un enlace público firmado que sirve un solo archivo durante 15 minutos, desde la dirección de
   omni, sin guardar nada.
3. Rechazar antes de enviar lo que Instagram no toma y explicar los fallos.

**No objetivos**
- Enlaces para compartir archivos con personas (por correo o chat): otra spec.
- Archivos de Messenger: ya van en la misma llamada (0051).

## 3. Actores, tenant y permisos
El agente envía como siempre (`conversations.reply`). El enlace no tiene sesión: la firma es la
única llave y lleva la empresa y el archivo, así nunca sirve el archivo de otra empresa.

## 4. Flujos
1. El agente adjunta `catalogo.pdf` en una conversación de Instagram y escribe «Aquí está».
2. El trabajo de envío firma un enlace para el archivo y se lo da a Instagram; Meta lo descarga
   mientras dura la llamada.
3. Después va el texto. El mensaje queda «Enviado».

## 5. Reglas
- El token es `empresa + archivo + vencimiento`, firmado con HMAC-SHA256 con una clave que sale
  del secreto del servidor (`AUTH_SECRET`) y no sirve para otra cosa. Cada intento de envío firma
  uno nuevo.
- La ruta `GET /api/public/v1/files/{token}` responde 404 igual para un token mal formado, de otra
  clave, vencido, o de un archivo que no está listo o no pertenece a un mensaje.
- Sirve el archivo desde omni con su tipo detectado, `nosniff`, `Content-Security-Policy:
  sandbox`, `Referrer-Policy: no-referrer` y `X-Robots-Tag: noindex`; nunca redirige al bucket.
- Límite de 300 pedidos por minuto y por IP.
- Sin dirección pública o sin bucket, el mensaje falla con `files_not_shared`.

## 6. Concurrencia e idempotencia
Cada archivo enviado guarda el id de Meta (spec 0029): un reintento no lo manda de nuevo. El
enlace no guarda estado, así que dos intentos no chocan.

## 7. Contratos
Sin cambios en la API del panel. Ruta pública nueva fuera del contrato, como las encuestas y las
bajas: `GET /api/public/v1/files/{token}` → el archivo o 404. Instagram pasa a tomar archivos en la
capacidad `FileFits`, así el envío de un tipo que no toma responde 422
`attachment_not_supported`.

## 8. Datos
Sin tablas nuevas.

## 9. UX
- Nada nuevo para adjuntar: el clip ya estaba.
- Fallos con motivo: «Instagram no pudo descargar el archivo; vuelve a enviarlo» (error `100`
  subcódigo `2018047` de Meta) y «omni no tiene una dirección pública para compartir el archivo
  con Instagram».

## 10. Observabilidad y auditoría
Los envíos cuentan en las métricas de Meta como los demás. El token nunca va a los logs.

## 11. Tests
- Dominio: el token vale con su clave y su plazo; vencido, de otra clave, cambiado o con la firma
  de otro archivo, no.
- Meta: Instagram manda el enlace y el Meta falso descarga el archivo; un tipo que no toma o un
  envío sin enlace son `ErrBadMedia`; un enlace que no responde da `100_2018047`.
- Integración: un PDF a Instagram llega con su tipo y tamaño, y el texto después; el enlace sirve
  sin sesión, no muestra el id del archivo, y uno alterado da 404; un GIF responde 422.
- Panel: los dos motivos de fallo se ven en el hilo.

## 12. Criterios de aceptación
- [ ] Dado un PDF en una conversación de Instagram, cuando lo envío, el cliente lo recibe.
- [ ] Dado un enlace vencido o alterado, nadie descarga el archivo.
- [ ] Dado un GIF, omni avisa y no manda nada.

## 13. Rollout
Directo. En producción necesita `APP_PUBLIC_URL` con HTTPS, que la instalación ya pide por los
webhooks.

## 14. Clarificaciones
- P: ¿Enlace prefirmado del bucket, como Chatwoot? → R: no: en una instalación propia el bucket
  suele estar en una red interna a la que Meta no llega; omni ya es público por los webhooks.
- P: ¿Guardar los enlaces en una tabla? → R: no hace falta: la firma y el vencimiento bastan y no
  hay nada que limpiar.
- P: ¿Cuánto dura? → R: 15 minutos: Meta lo descarga durante la llamada, y cada reintento firma
  otro.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- `domain/shared.go` firma y lee el token; `app/shared.go` da el enlace y abre el archivo sin
  redirigir; `adapters/http/shared.go` es la ruta pública.
- `channels.OutboundFile.URL` lleva el enlace; `metaFiles.byLink()` elige el enlace para Instagram
  y el envío en la llamada para Messenger.
- Meta descarga mientras corre la llamada, así que el envío usa el cliente de archivos, con su
  tiempo de espera largo.
- Para probar: [guía de Messenger e Instagram](../../docs/guides/channels/MESSENGER_INSTAGRAM.md),
  Paso 7.
