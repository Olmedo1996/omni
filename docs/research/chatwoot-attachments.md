# Chatwoot: adjuntos en todos los canales (comportamiento)

> Leído en Chatwoot v4.20.3 (solo comportamiento, nada de `enterprise/`, nada de código copiado). Fecha: 2026-12-17. Para la spec [0029](../../specs/0029-attachments/spec.md). Complementa [chatwoot-features.md](chatwoot-features.md) (M3, W6, Cv26, C14) y [chatwoot-issues.md](chatwoot-issues.md) (#16414).

## 1. Modelo

- Tabla `attachments` (`app/models/attachment.rb:1-21 @v4.20.3`): `account_id`, `message_id` (obligatorio), `file_type`, `extension`, `external_url`, coordenadas, `fallback_title` y `meta`. El archivo real va en ActiveStorage (`has_one_attached :file`, `:45`), con sus tablas `active_storage_blobs` y `active_storage_attachments`.
- `file_type` (`:49-50`) mezcla archivos y cosas que no lo son: `image`, `audio`, `video`, `file`, `location`, `fallback`, `share`, `story_mention`, `contact`, `ig_reel`, `ig_post`, `ig_story`, `embed`. Ubicación y contacto se guardan como «adjunto» sin archivo.
- El tipo se decide por el `content_type` que declara quien sube (`app/helpers/file_type_helper.rb:3-10 @v4.20.3`): `image/*` de una lista corta, `video/*` de otra, cualquier `audio/`, y el resto `file`.
- Hasta **15 adjuntos por mensaje** (`app/models/message.rb:46 @v4.20.3`, validado al añadir, `:142`).
- Borrar el mensaje borra sus adjuntos (`dependent: :destroy`, `message.rb:142`); ActiveStorage purga el archivo en segundo plano.

## 2. Almacenamiento

- ActiveStorage con servicio elegido por `ACTIVE_STORAGE_SERVICE` (`config/environments/production.rb:43 @v4.20.3`): disco local por defecto, S3, GCS, Azure o «S3 compatible» con endpoint y `force_path_style` (`config/storage.yml:9-48 @v4.20.3`).
- **Disco local por defecto** en producción: con más de una réplica los archivos no se ven entre réplicas si no se comparte el volumen.
- Las URL de archivo (`attachment.rb:57-59`) son rutas de ActiveStorage con el **id firmado del blob** que redirigen (301) al archivo. El id firmado no caduca: quien tenga el enlace descarga el archivo sin sesión. `download_url` (`:62-65`) da la URL directa del servicio, pensada para que los proveedores la descarguen.
- Miniaturas de 250 px de ancho para imágenes con las variantes de ActiveStorage (`:67-77`), que procesan la imagen en el servidor (libvips o ImageMagick). Si la imagen no se puede procesar, sin miniatura.

## 3. Subida desde el panel y desde el widget

- Dos caminos según `DIRECT_UPLOADS_ENABLED` (`app/javascript/shared/store/globalConfig.js:14,47 @v4.20.3`):
  - Sin subida directa, el archivo viaja en el `multipart` del mismo POST que crea el mensaje (`app/builders/messages/message_builder.rb:51-61 @v4.20.3`).
  - Con subida directa, el navegador pide una URL a `/rails/active_storage/direct_uploads` (panel, `ReplyBottomPanel.vue:294`) o a `/api/v1/widget/direct_uploads` (widget, `ChatAttachment.vue:86`), sube al almacenamiento y luego manda el id firmado con el mensaje. Requiere que el navegador llegue al almacenamiento y tenga CORS.
- El widget acepta adjuntos si el inbox tiene la marca activa (W6, `app/models/channel/web_widget.rb:50-55 @v4.20.3`).
- **Tamaño**: `MAXIMUM_FILE_UPLOAD_SIZE`, 40 MB por defecto, configurable por el super admin (`attachment.rb:213-218`; `config/installation_config.yml:92`). El servidor **solo** lo valida en mensajes del widget (`should_validate_file?`, `attachment.rb:192-198`); en el panel lo valida el navegador.
- **Tipos**: lista permitida (`attachment.rb:27-40`) con imágenes, audio y vídeo de cualquier subtipo, PDF, texto, CSV, JSON, XML, Office, OpenDocument, ZIP, 7z, RAR, TAR y PKCS12. Igual que el tamaño, solo se aplica al widget en el servidor.
- Un blob que se adjunta por id firmado se comprueba que sea de la misma cuenta (`file_blob_within_account`, `:203-205`).
- Reenviar un mensaje reutiliza los blobs de los adjuntos elegidos (`message_builder.rb:81-86`).

## 4. WhatsApp Cloud

- **Entrada**: al procesar el webhook, el mismo job pide a Graph la URL del medio por su id y lo descarga con el token del canal (`app/services/whatsapp/incoming_message_whatsapp_cloud_service.rb:11-28 @v4.20.3`). Un 401 marca el canal con error de autorización. El nombre original del documento se conserva. El pie (`caption`) pasa a ser el texto del mensaje (`incoming_message_base_service.rb:131-149`).
- Si la descarga falla, el mensaje se guarda **sin** adjunto y sin aviso (`:138`).
- Sticker cuenta como imagen y la nota de voz como audio (`incoming_message_service_helpers.rb:45-53`).
- **Salida**: solo se envía el **primer** adjunto del mensaje (`app/services/whatsapp/providers/whatsapp_cloud_service.rb:144-162 @v4.20.3`); los demás se pierden sin aviso. El tipo es `image`, `audio`, `video` o `document`; el texto va como pie salvo en audio y sticker (`:188-195`).
- Desde hace poco sube primero el archivo a Graph (`/media`) y envía por id, porque que Meta lo descargue de una URL está limitado por red de origen y da errores 131053 intermitentes (`app/services/whatsapp/media_upload_service.rb:1-20 @v4.20.3`). Si la subida falla, vuelve a mandar la URL.
- Una nota de voz grabada en el panel se marca y se manda como `voice` si es `audio/ogg` (`whatsapp_cloud_service.rb:169-186`).

## 5. Telegram

- **Entrada**: dentro del job, `getFile` da la ruta y se descarga (`app/services/telegram/incoming_message_service.rb:144-166 @v4.20.3`). De las fotos toma la mayor resolución. Si la ruta viene vacía, el mensaje queda sin adjunto (`:148-151`). La Bot API no deja descargar archivos de más de 20 MB.
- **Salida** (`app/services/telegram/send_attachments_service.rb:1-30 @v4.20.3`): fotos y vídeos se agrupan en un `sendMediaGroup` por URL; audios en otro grupo; los documentos se mandan uno a uno en `multipart`, porque por URL Telegram solo acepta GIF, PDF y ZIP. Si una parte falla, el resto no se manda.
- El documento se copia a un archivo temporal con el nombre original para que Telegram lo muestre (`:95-108`).

## 6. Panel

- Burbujas por tipo: imagen, audio, vídeo, archivo, ubicación, contacto, «fallback» y no soportado (`app/javascript/dashboard/components-next/message/bubbles/ @v4.20.3`).
- Galería de archivos de la conversación (Cv26): `GET conversations/:id/attachments`, paginada, más reciente primero (`app/controllers/api/v1/accounts/conversations_controller.rb:30-37 @v4.20.3`). Y de todos los del contacto (C14, `config/routes.rb:297`).
- El editor de respuestas acepta pegar imágenes y arrastrar archivos; el editor de texto enriquecido limita imágenes incrustadas a 4 MB (`WootWriter/Editor.vue:128`).

## 7. Problemas que vemos

| Problema | Dónde | Qué hacemos en Omni |
|---|---|---|
| Descargar el medio dentro del job que crea el mensaje: un fallo transitorio repite el job y duplica el mensaje (#16414); un fallo definitivo deja el mensaje sin adjunto y sin aviso. | `incoming_message_base_service.rb:131-149` | El mensaje y sus adjuntos pendientes se guardan idempotentes; la descarga es otro job, reintentable, que solo rellena el adjunto. Un fallo definitivo se ve en el panel. |
| Enlaces de archivo que no caducan y no piden sesión. | `attachment.rb:57-65` | Bucket privado. El panel y el widget piden un enlace de pocos minutos que comprueba tenant y acceso a la conversación. |
| Tamaño y tipo solo validados en el servidor para el widget. | `attachment.rb:192-198` | Mismas reglas en el servidor para todos los caminos. |
| WhatsApp manda solo el primer adjunto. | `whatsapp_cloud_service.rb:145` | Un mensaje de WhatsApp por archivo; el texto va con el primero. |
| Telegram corta a mitad un envío con varios adjuntos y no dice cuáles salieron. | `send_attachments_service.rb:15-30` | Estado de entrega por adjunto; un reintento no repite los que ya salieron. |
| Disco local por defecto: no escala a varias réplicas. | `production.rb:43` | Siempre S3 (ADR-0032), RustFS en el compose. |
| Procesar imágenes en el servidor para miniaturas (superficie de ataque de los decodificadores). | `attachment.rb:67-77` | Sin procesamiento en el servidor en la primera versión. |

## 8. Ubicaciones

- **Modelo**: una ubicación es un adjunto con `file_type: location` y sin archivo; guarda `coordinates_lat`, `coordinates_long` (flotantes, 0 por defecto) y un `fallback_title` (`app/models/attachment.rb:6-7` @v4.20.3).
- **WhatsApp**: guarda latitud, longitud, `"nombre, dirección"` (cortado a 255) y la `url` que manda Meta (`app/services/whatsapp/incoming_message_base_service.rb:151-161` @v4.20.3).
- **Telegram**: guarda latitud y longitud; de un `venue` solo toma el título (`app/services/telegram/incoming_message_service.rb:168-177`, `198-202` @v4.20.3).
- **Panel**: una burbuja con icono de flecha, el título y el botón «Ver en el mapa», que abre `https://maps.google.com/?q=lat,long` (`app/javascript/dashboard/components-next/message/bubbles/Location.vue:25-38` @v4.20.3). No dibuja ningún mapa dentro del chat.
- **Salida**: no encontramos forma de que el agente mande una ubicación por WhatsApp ni Telegram, ni de que el visitante del widget comparta la suya.
- **Lo que cambiamos**: Omni guarda la ubicación en el mensaje (no es un archivo), conserva la dirección de un `venue` de Telegram, y dibuja un mapa pequeño con un pin usando teselas de OpenStreetMap sin clave, además de los enlaces para abrirla fuera.
