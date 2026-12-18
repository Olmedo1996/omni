# 0029 · Adjuntos y ubicaciones en todos los canales

**Estado:** Draft · **Módulo dueño:** `attachments` (nuevo), con cambios en `conversations`, `channels` (WhatsApp, Telegram), `webchat`, `inboxes` y web · **Fecha:** 2026-12-17

## 1. Problema

Omni todavía no guarda archivos. Una foto, un audio o un PDF que llega por WhatsApp o Telegram se muestra como una tarjeta con el pie de foto («Abre WhatsApp para verlo»), y el agente no puede mandar un archivo por ningún canal. El widget web salió sin botón de adjuntar a la espera de esta spec ([0028 §15 P1](../0028-web-widget/spec.md)).

En atención al cliente los archivos son parte del trabajo diario: comprobantes de pago, fotos de un producto roto, facturas, capturas de pantalla. Sin adjuntos, el agente tiene que salir de Omni para ver lo que manda el cliente.

Cómo lo hace Chatwoot y qué le falla: [docs/research/chatwoot-attachments.md](../../docs/research/chatwoot-attachments.md). Lo principal: descarga el medio dentro del job que crea el mensaje (duplicados, #16414), sus enlaces de archivo no caducan, valida tamaño y tipo solo para el widget, WhatsApp manda solo el primer adjunto y Telegram corta a mitad.

Backlog: M3 (adjuntos), W6 (adjuntos del widget), media de Ch8 WhatsApp y Ch9 Telegram.

## 2. Objetivos / No objetivos

**Objetivos**
- Guardar en S3 (ADR-0032) los archivos que entran por WhatsApp, Telegram y el widget, y los que sube un agente.
- Ver en la conversación imágenes, audio y vídeo en línea, y descargar documentos.
- Mandar archivos desde el panel por WhatsApp, Telegram y el widget, con texto opcional.
- Adjuntar archivos desde el widget (W6), con una marca para desactivarlo.
- Enlaces de descarga que caducan y comprueban tenant y acceso.
- Las mismas reglas de tamaño y tipo en el servidor para todos los caminos.
- S3 en el compose de producción (RustFS), que la spec 0025 dejó para esta.
- Mostrar las ubicaciones que mandan los clientes por WhatsApp y Telegram con un mapa pequeño y un pin dentro del chat, y enlaces para abrirlas en OpenStreetMap y Google Maps (§5.12).
- Que el admin elija qué tipos de archivo acepta cada bandeja de lo que mandan los clientes (§5.14).

**No objetivos** (cada uno con su sitio)
- Galería de archivos de la conversación y del contacto (Cv26, C14): spec propia después de esta. Ver P8.
- Adjuntos en respuestas guardadas y macros ([0024 §2](../0024-canned-responses-and-macros/spec.md)): siguen fuera.
- Grabar notas de voz desde el panel. Ver P8.
- Miniaturas o cualquier procesamiento de imagen en el servidor. Ver P6.
- Antivirus. Ver P7.
- Reenviar un mensaje con sus adjuntos a otra conversación.
- Contactos de WhatsApp y Telegram siguen como hoy (texto en el cuerpo); no son archivos.
- Mandar una ubicación desde el panel o compartirla desde el widget (Chatwoot tampoco lo hace).
- Un mapa interactivo con zoom y capas: el mapa del chat es una vista fija con un pin.
- Email (no existe el canal todavía).

## 3. Actores, tenant y permisos

- **Agente** con acceso a la conversación (miembro del inbox o admin, mismas reglas que leer mensajes): sube archivos, los manda y los descarga.
- **Visitante del widget**: sube y descarga archivos solo de su conversación, con su token de visitante (0028). Nunca ve archivos de notas internas.
- **Contacto de WhatsApp o Telegram**: manda archivos; Omni los descarga del proveedor.
- **Admin**: activa o desactiva los adjuntos del widget en la pestaña de apariencia o seguridad del inbox.
- Todo archivo lleva `tenant_id`, que sale de la sesión o del token validado, nunca del payload. La clave en S3 es `t/{tenant_id}/a/{attachment_id}`; el nombre del archivo nunca forma parte de la clave.
- Sin permiso sobre la conversación: 404, igual que leer un mensaje ajeno (no se revela que existe).

## 4. Flujos

### Principal: el cliente manda un archivo (WhatsApp, Telegram)
1. Llega el webhook. La ingesta guarda el mensaje como hoy (idempotente por `provider_message_id`) y, en la **misma transacción**, una fila de adjunto `pending` con la referencia del medio del proveedor (id de medio de Meta, `file_id` de Telegram), el nombre original si viene y el tipo declarado.
2. En esa transacción se encola con `InsertTx` el job `attachments.fetch` por adjunto.
3. El job, fuera de cualquier transacción, pide al proveedor el archivo y lo sube a S3 en streaming, cortando al pasar el límite. Luego, en una transacción corta, marca el adjunto `ready` con tamaño, tipo detectado y SHA-256, y emite `message.updated`.
4. El panel muestra «Descargando archivo…» mientras está `pending`, y la vista previa cuando pasa a `ready`.

### Principal: el agente manda un archivo
1. El agente arrastra, pega o elige hasta 10 archivos en el editor. El panel comprueba tamaño y tipo antes de subir y avisa si el canal no admite alguno (P2).
2. Cada archivo se sube con `POST /api/v1/conversations/{id}/uploads` (ver P1). El servidor lo valida, lo guarda en S3 y crea un adjunto `ready` **sin mensaje** (`message_id` nulo), ligado a la conversación y al agente. Devuelve su id.
3. El agente envía. `POST .../messages` lleva `attachment_ids` y el texto (opcional si hay archivos). En una transacción se crea el mensaje y se ligan los adjuntos (`UPDATE … WHERE message_id IS NULL AND conversation_id = … AND uploaded_by = … FOR UPDATE`). Se encola la entrega como hoy.
4. El job de entrega manda los archivos al proveedor (§5.5) y actualiza el estado de entrega.

### Principal: el visitante del widget manda un archivo
Igual que el agente, con `POST /widget/v1/uploads` y el token del visitante. Si todavía no hay conversación, el adjunto queda ligado al visitante y la conversación se crea con el primer mensaje, como hoy.

### Principal: ver o descargar
El panel y el widget piden `GET …/attachments/{id}/content` (P1). El servidor comprueba sesión, tenant y acceso a la conversación, y sirve el archivo. Las imágenes, el audio y el vídeo se muestran en línea; el resto se descarga.

### Principal: el cliente manda una ubicación (WhatsApp, Telegram)
1. Llega el webhook con una ubicación. La ingesta guarda el mensaje como hoy, con `content_type = location`, y además la latitud, la longitud, el nombre y la dirección si vienen (WhatsApp `location.name` y `location.address`; Telegram `location` o `venue`, del que hoy se pierden las coordenadas).
2. El cuerpo del mensaje sigue siendo el texto legible de hoy («Nombre, dirección» o las coordenadas), así la búsqueda, las notificaciones y la vista previa de la lista no cambian.
3. El panel dibuja la tarjeta de ubicación (§9): mapa pequeño con el pin, nombre y dirección, y los enlaces «Abrir en OpenStreetMap» y «Abrir en Google Maps».
4. No hay job ni descarga: la ubicación llega entera en el webhook.

### Alternativos y de fallo
- **Ubicación con coordenadas fuera de rango** (latitud fuera de −90..90 o longitud fuera de −180..180): se guarda el texto y no las coordenadas; el panel muestra la tarjeta sin mapa.
- **Sin servidor de mapas** (`MAP_TILES_URL=off`) o las teselas no cargan: la tarjeta muestra el nombre, la dirección y los enlaces, sin el mapa.
- **Archivo de un tipo que la bandeja no acepta** (P9): si llega por WhatsApp o Telegram, Omni no lo descarga; el adjunto queda `failed` con motivo `kind_not_accepted` y la conversación muestra «El cliente envió un archivo comprimido y esta bandeja no los acepta.». Por el widget, el selector solo ofrece los tipos aceptados y el servidor responde 415 `attachment_kind_not_accepted`.
- **Archivo demasiado grande o de tipo no permitido**: 413 o 415 al subir, con el límite en el error. Desde un proveedor: el adjunto queda `failed` con motivo `too_large` o `type_not_allowed`, y el panel dice «El archivo es demasiado grande para Omni. Ábrelo en WhatsApp.».
- **El proveedor no entrega el medio** (token caducado, medio borrado, 404): reintentos con espera creciente; al agotarse, `failed` con motivo `unavailable`. Un 401 de Meta además marca la salud del canal como hace hoy la comprobación de 0023.
- **S3 no responde**: la subida devuelve 503 y el panel deja reintentar; el job de descarga reintenta.
- **El agente sube y no envía**: el adjunto sin mensaje se borra a las 24 h (job `attachments.sweep`, borra de S3 y luego la fila).
- **Mensaje de WhatsApp fuera de la ventana de 24 h**: no se pueden mandar archivos sueltos (solo plantillas), igual que el texto hoy.
- **Un archivo no lo admite el canal** (p. ej. 30 MB por WhatsApp como imagen): el panel lo dice antes de subir. Si aun así llega al servidor, el envío falla con un código claro y no se manda nada de ese mensaje.
- **Telegram rechaza uno de varios archivos**: los que salieron conservan su id de proveedor; el reintento solo manda los que faltan (§6).

## 5. Reglas de negocio e invariantes

1. **Límite de tamaño** por archivo: `ATTACHMENTS_MAX_MB`, 25 MB por defecto (P2). Se aplica en el servidor a todo camino: panel, widget y descarga de proveedores.
2. **Tope por canal** al mandar, además del límite: WhatsApp imagen 5 MB, audio y vídeo 16 MB, documento 100 MB; Telegram 50 MB. Al recibir de Telegram, la Bot API no entrega más de 20 MB.
3. **Tipos permitidos** (P3): imágenes (JPEG, PNG, GIF, WebP, HEIC), audio (MP3, OGG/Opus, AAC/M4A, AMR, WAV), vídeo (MP4, 3GP, WebM, MOV), PDF, texto plano, CSV, Office y OpenDocument, ZIP. El tipo se detecta por los primeros bytes del archivo, no por lo que declara quien sube; si no coinciden con la extensión, se toma el detectado. Nunca se sirve en línea HTML, SVG ni XML.
4. **Hasta 10 archivos por mensaje** (P4). En WhatsApp cada archivo es un mensaje del proveedor; el texto va como pie del primero que lo admita, o como texto aparte si ninguno lo admite (audio, sticker).
5. Un mensaje tiene texto, archivos o ambos. El cuerpo puede quedar vacío si hay al menos un archivo. Los mensajes antiguos con el tipo como cuerpo («image») se limpian en la migración.
6. Las **notas internas** pueden llevar archivos; nunca se mandan al proveedor ni las ve el visitante.
7. Un adjunto pertenece a un solo mensaje y no cambia de mensaje. Solo quien lo subió puede ligarlo, a un mensaje de la misma conversación (o del mismo visitante en el widget).
8. **Estados** del adjunto: `pending` (entrante, sin descargar), `ready`, `failed`. Solo `ready` se puede descargar o mandar.
9. **Servir el archivo**: siempre con `X-Content-Type-Options: nosniff`, `Content-Security-Policy: sandbox`, el tipo detectado y, salvo imagen, audio y vídeo, `Content-Disposition: attachment` con el nombre original saneado.
10. **Borrado**: borrar un inbox, una conversación o la empresa borra sus adjuntos (fila en cascada; el archivo en S3 lo borra el job `attachments.sweep` a partir de una tabla de borrados pendientes, nunca dentro de la transacción).
11. Los logs nunca llevan el nombre del archivo ni su contenido; sí el id, el tamaño y el tipo.
12. **Ubicación**: un mensaje `location` guarda latitud y longitud (las dos o ninguna, dentro de rango), y nombre y dirección opcionales (máx. 255 cada uno). Una ubicación no es un adjunto: no pasa por S3 ni cuenta para el límite de archivos. Los logs nunca llevan coordenadas.
13. **Mapa**: el navegador del agente pide las teselas al servidor de `MAP_TILES_URL` (por defecto las teselas públicas de OpenStreetMap, sin clave). Ese servidor ve la IP del agente y la zona del mapa; con `MAP_TILES_URL=off` no se pide nada fuera de Omni. El mapa siempre muestra «© OpenStreetMap», como pide su política de uso, y una instalación con mucho tráfico debe apuntar a un servidor propio o a un proveedor (MapTiler, Stadia, Thunderforest) con su clave en la URL.
14. **Tipos que acepta la bandeja** (P9): cada bandeja guarda qué clases de archivo acepta de los clientes: `image`, `audio`, `video`, `document`, `archive` (comprimidos: ZIP). Por defecto todas menos `archive`. Solo afecta a lo que entra (WhatsApp, Telegram, widget); los agentes pueden mandar cualquier tipo de §5.3. Cambiarlo no toca los archivos ya guardados.

## 6. Concurrencia e idempotencia

| Operación | Riesgo | Mecanismo |
|---|---|---|
| Webhook repetido con el mismo medio | Dos adjuntos, dos descargas | El adjunto se crea solo cuando el mensaje se inserta (mismo `ON CONFLICT` del mensaje); unique `(message_id, position)`. |
| Job de descarga repetido o en dos réplicas | Doble subida a S3 | River da un job por adjunto (clave única); la clave en S3 es fija por id, así que repetir sobrescribe lo mismo. `UPDATE … SET status='ready' WHERE status='pending'`. |
| Dos envíos con el mismo upload | Un archivo en dos mensajes | `UPDATE attachments SET message_id = $1 WHERE id = ANY($2) AND message_id IS NULL … FOR UPDATE`; si no se ligan todos, la transacción se deshace con 409. |
| Reintento de envío con el mismo `client_message_id` | Mensaje y archivos duplicados | Igual que hoy: unique `(conversation_id, client_message_id)` devuelve el mensaje existente. |
| Reintento de entrega a mitad (varios archivos) | Repetir los que ya salieron | Cada adjunto guarda su `provider_message_id` al salir; el job manda solo los que no lo tienen. |
| Barrido de huérfanos contra un envío en curso | Borrar un archivo que se está ligando | El barrido borra con `FOR UPDATE SKIP LOCKED` y `message_id IS NULL AND created_at < now() - 24h`; el envío bloquea la fila. |

## 7. Contratos

### API del panel (`/api/v1`, sesión de agente)
- `POST /conversations/{id}/uploads` · `multipart/form-data` con un archivo (P1). 201 `{id, filename, content_type, size, kind}`. Errores: 404, 413 (`attachment_too_large`, con `max_bytes`), 415 (`attachment_type_not_allowed`), 503 (`storage_unavailable`). Límite de peticiones por usuario.
- `POST /conversations/{id}/messages` añade `attachment_ids: uuid[]` (máx. 10). `body` pasa a ser opcional si hay adjuntos. 409 `attachment_not_available` si alguno no existe, no es del usuario o ya tiene mensaje; 422 `attachment_not_supported_by_channel` (con el id y el motivo).
- `GET /attachments/{id}/content` · sirve el archivo (con `Range`) o redirige a una URL prefirmada de 5 minutos si `S3_PUBLIC_ENDPOINT` está configurado (P1). 404 sin acceso; 409 `attachment_not_ready`.
- Cada mensaje en las respuestas añade `attachments: [{id, kind, filename, content_type, size, status, failure_reason}]`. `kind`: `image | audio | video | document | archive`.
- Cada mensaje añade `location: {latitude, longitude, name, address} | null` (solo en mensajes `location` con coordenadas válidas).
- `GET /inboxes/{id}` y su `PATCH` añaden `incoming_file_kinds: string[]` (P9); un valor fuera de la lista da 422.
- La configuración pública que el panel ya pide al arrancar añade `map_tiles_url` (vacío si no hay mapa).
- `GET /webchat/{inbox}/settings` y su `PUT` añaden `allow_attachments` (por defecto `true`).

### API pública del widget (`/widget/v1`, token de visitante)
- `POST /uploads` y `GET /attachments/{id}/content`, mismas reglas; solo de la conversación del visitante, nunca de notas.
- `POST /messages` añade `attachment_ids`. 403 `attachments_disabled` si el inbox los desactivó.
- La configuración del widget añade `allow_attachments`, `max_bytes` y `accepted_kinds` (los de P9), para que el selector solo ofrezca esos.

### Proveedores (dentro de los jobs, nunca en una transacción)
- **WhatsApp**: entrada con `GET /{media_id}` y luego la URL que devuelve, con el token del canal. Salida subiendo a `POST /{phone_number_id}/media` y mandando por id (evita el límite de descargas de Meta que vio Chatwoot, error 131053).
- **Telegram**: entrada con `getFile` y la descarga de la Bot API. Salida en `multipart` con `sendPhoto`, `sendVideo`, `sendAudio`, `sendVoice` o `sendDocument`, uno por archivo, con el pie en el primero.
- **Widget**: no hay proveedor; el visitante descarga con su token.

### Tiempo real
- `message.updated` (ya existe, sin contenido) también cuando un adjunto cambia de estado. El panel vuelve a pedir el mensaje.
- El widget recibe el mismo aviso por su WebSocket de visitante.

## 8. Datos

Migración nueva:
- `attachments`: `id`, `tenant_id`, `conversation_id`, `message_id` (nulo mientras es una subida sin enviar), `position`, `uploaded_by_type` (`user | visitor | provider`), `uploaded_by_id`, `kind`, `filename` (saneado, máx. 255), `content_type`, `size_bytes`, `sha256`, `status` (`pending | ready | failed`), `failure_reason`, `provider_media_ref` (cifrado no hace falta: es un id del proveedor), `provider_message_id` (por adjunto, al salir), `created_at`, `updated_at`.
  - FK compuesta `(tenant_id, conversation_id)` y `(tenant_id, message_id)` con `ON DELETE CASCADE`. Unique `(message_id, position)`.
  - Índice parcial `(created_at) WHERE message_id IS NULL` para el barrido.
  - RLS por `tenant_id` como el resto.
- `attachment_deletions`: `storage_key`, `tenant_id`, `created_at`. Un trigger `AFTER DELETE` en `attachments` inserta la clave, así el borrado en cascada no pierde archivos en S3 y la red queda fuera de la transacción.
- `messages.body`: el `CHECK` pasa a `length(body) BETWEEN 0 AND 20000`; la regla «texto o archivos» vive en el servicio. Los mensajes con `content_type` de medio y `body = content_type` quedan con cuerpo vacío.
- `webchat_widgets.allow_attachments boolean NOT NULL DEFAULT true`.
- `messages`: `location_latitude double precision`, `location_longitude double precision`, `location_name text`, `location_address text`, con `CHECK` de rango, de largo (255) y de «las dos coordenadas o ninguna». Los mensajes `location` anteriores se quedan sin coordenadas (solo texto), salvo los de WhatsApp cuyo cuerpo son coordenadas, que la migración no intenta interpretar.
- `inboxes.incoming_file_kinds text[] NOT NULL DEFAULT '{image,audio,video,document}'` con `CHECK` de que cada valor esté en la lista (P9).
- Retención: el archivo vive lo mismo que su mensaje. La política general de retención de mensajes sigue pendiente de su ADR.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@v4.20.3) | Omni | Por qué cambia |
|---|---|---|---|
| Archivo | ActiveStorage, disco local por defecto (`production.rb:43`) | Siempre S3 (RustFS en el compose) | Varias réplicas sin volumen compartido |
| Tipos de adjunto | 13 valores, mezcla ubicación y contacto (`attachment.rb:49-50`) | `image`, `audio`, `video`, `document` | Ubicación y contacto no son archivos |
| Descarga entrante | En el job que crea el mensaje (`incoming_message_base_service.rb:131`) | Job aparte con estado visible | Duplicados (#16414) y fallos silenciosos |
| Enlaces | Id firmado sin caducidad (`attachment.rb:57`) | Petición autenticada o URL de 5 min | Un enlace filtrado no da acceso para siempre |
| Validación | Solo widget (`attachment.rb:192`) | Todo camino, por contenido | El navegador no es una frontera de seguridad |
| Límite por mensaje | 15 (`message.rb:46`) | 10 | WhatsApp manda uno por mensaje; 10 ya es mucho |
| WhatsApp salida | Solo el primero (`whatsapp_cloud_service.rb:145`) | Uno por archivo | No perder archivos sin aviso |
| Miniaturas | Variantes en el servidor (`attachment.rb:67`) | El navegador muestra el original | Sin decodificar imágenes ajenas en el servidor |
| Ubicación | Adjunto sin archivo con coordenadas (`attachment.rb:6-7`); burbuja con enlace a Google Maps, sin mapa (`Location.vue:25-38`) | Campos del mensaje; mapa pequeño de OpenStreetMap y enlaces a OpenStreetMap y Google Maps | Ver la zona sin salir del chat, sin clave de pago |
| `venue` de Telegram | Solo el título (`telegram/incoming_message_service.rb:198-202`) | Título, dirección y coordenadas | No perder dónde es |
| Tipos por bandeja | No existe; solo una lista fija para el widget | El admin elige qué clases acepta cada bandeja | Bloquear comprimidos u otros tipos según el uso |

## 9. UX

Siguiendo libredesk (comportamiento) y `docs/design/UX_PRINCIPLES.md`:
- **Editor**: botón de clip, arrastrar sobre la conversación y pegar imágenes. Los archivos aparecen como fichas encima del editor con nombre, tamaño, barra de subida y una X para quitarlos. Enviar se habilita con texto o con al menos un archivo listo. Si el canal no admite un archivo, la ficha lo dice en rojo y no se puede enviar hasta quitarlo.
- **Mensaje**: imagen con su proporción, ancho máximo 320 px, carga diferida y clic para verla grande (Esc cierra, flechas pasan entre las imágenes del mensaje); audio y vídeo con el reproductor del navegador; documento como ficha con icono, nombre, tamaño y botón de descargar. Varias imágenes forman una cuadrícula.
- **Estados**: «Descargando archivo…» (pendiente), «No se pudo descargar el archivo. Ábrelo en WhatsApp.» (fallido, con el motivo), y sin conexión la ficha muestra reintentar.
- **Widget**: botón de clip si `allow_attachments`; mismas fichas y vistas, sin cuadrícula grande. Se mantiene dentro del presupuesto de 60 KB del widget (ADR-0044).
- **Ajustes del widget**: interruptor «Permitir que los visitantes adjunten archivos».
- **Tarjeta de ubicación**: mapa fijo de 280 × 160 px con el pin en el centro (zoom 16), armado con unas pocas teselas como imágenes, sin librería de mapas; debajo, nombre y dirección (o las coordenadas si no hay nombre) y los enlaces «Abrir en OpenStreetMap» y «Abrir en Google Maps», que abren otra pestaña. Clic en el mapa abre OpenStreetMap. Atribución «© OpenStreetMap» en la esquina. Las teselas cargan en diferido; si fallan, la tarjeta queda sin mapa. El widget no muestra ubicaciones porque solo las mandan contactos de WhatsApp y Telegram.
- **Ajustes de la bandeja** (P9): sección «Archivos que acepta de los clientes» con casillas Imágenes, Audio, Vídeo, Documentos (PDF, Word, Excel, texto) y Comprimidos (ZIP), y una línea que aclara que los agentes pueden mandar cualquier tipo.
- **Archivo no aceptado**: ficha gris con «El cliente envió un archivo comprimido y esta bandeja no los acepta.» y enlace a los ajustes para un admin.
- Accesibilidad: la ficha anuncia el progreso con `aria-live`; las imágenes llevan el nombre del archivo como `alt`.
- El código del visor y del reproductor se carga en diferido para no tocar el presupuesto inicial del panel (250 KB, ADR-0023).

## 10. Observabilidad y auditoría

- Métricas: `omni.attachments.uploaded` y `omni.attachments.fetched` (por canal y resultado), `omni.attachments.bytes` (histograma de tamaño), `omni.attachments.fetch.duration`, `omni.attachments.sweep.deleted`.
- Logs con id, tamaño, tipo y motivo de fallo; nunca nombre ni contenido.
- Spans en subida, descarga del proveedor y escritura en S3.
- Auditoría: cambiar `allow_attachments` del widget y los tipos que acepta una bandeja.
- Métrica `omni.attachments.rejected` (por canal y clase) para los archivos que una bandeja no acepta.

## 11. Tests

- **Unitarios**: detección de tipo por contenido (incluido un HTML con extensión `.png`), saneado de nombre, topes por canal, reparto en mensajes de WhatsApp, cabeceras al servir, clase de archivo (`archive` para ZIP), lectura de ubicación de WhatsApp y de Telegram (`location` y `venue`) con coordenadas fuera de rango, y cálculo de teselas y posición del pin en el panel.
- **Integración** (Postgres y RustFS de desarrollo): subir, ligar y servir; webhook de WhatsApp y de Telegram con medio contra los simuladores (que ganan endpoints de medios); fallo del proveedor hasta `failed`; barrido de huérfanos; borrado en cascada que llega a S3.
- **Concurrencia**: dos envíos con el mismo upload (uno gana, el otro 409); webhook repetido (un adjunto); job de descarga duplicado; barrido contra envío en curso.
- **Aislamiento de tenant** (`tests/isolation`): descargar un adjunto de B con sesión de A (404); ligar un upload de B a un mensaje de A (409); visitante que pide el adjunto de otra conversación o de una nota (404); la clave de S3 lleva el tenant del adjunto. Se declaran las tablas `attachments` y `attachment_deletions` y los jobs `attachments.fetch` y `attachments.sweep`. Se añade el caso de `docs/MULTITENANCY_SECURITY.md` §9 «Tenant A cannot download a Tenant B attachment».
- **E2E**: el agente manda una imagen por el widget y el visitante la ve; el visitante manda un PDF y el agente lo descarga; con el simulador de WhatsApp entra una imagen y se ve en la conversación; con el simulador entra una ubicación y se ve la tarjeta con sus enlaces (las teselas se sirven desde un servidor de prueba local); un ZIP por WhatsApp a una bandeja que no acepta comprimidos queda como no aceptado y no se descarga.

## 12. Criterios de aceptación

- [ ] Dado un contacto de WhatsApp que manda una foto con pie, cuando llega el webhook, entonces la conversación muestra el pie y, al terminar la descarga, la foto en línea.
- [ ] Dado un medio que el proveedor ya no entrega, cuando se agotan los reintentos, entonces el mensaje muestra que no se pudo descargar y por qué.
- [ ] Dado un agente con tres archivos en el editor, cuando envía por WhatsApp, entonces salen tres mensajes de WhatsApp, el texto con el primero, y el estado de entrega se ve en el mensaje de Omni.
- [ ] Dado un archivo de 26 MB con el límite por defecto, cuando el agente o el visitante lo sube, entonces recibe 413 y el panel dice el límite.
- [ ] Dado un HTML renombrado a `.png`, cuando se sube, entonces se rechaza por tipo.
- [ ] Dado un agente de la empresa A, cuando pide un adjunto de la empresa B por su id, entonces recibe 404.
- [ ] Dado un upload sin enviar de hace más de 24 h, cuando corre el barrido, entonces desaparece de la base y de S3.
- [ ] Dado un widget con adjuntos desactivados, cuando el visitante intenta subir, entonces recibe 403 y no ve el botón.
- [ ] Dado el compose de producción, cuando se instala con `scripts/init-env.sh`, entonces S3 arranca con su bucket y el humo de `prod-local.sh` sube y descarga un archivo.
- [ ] Dado un contacto de WhatsApp que manda una ubicación con nombre, cuando llega el webhook, entonces la conversación muestra el mapa con el pin, el nombre, la dirección y los enlaces a OpenStreetMap y Google Maps.
- [ ] Dado `MAP_TILES_URL=off`, cuando llega una ubicación, entonces la tarjeta muestra los enlaces sin mapa y el navegador no pide nada fuera de Omni.
- [ ] Dada una bandeja que no acepta comprimidos, cuando un contacto manda un ZIP, entonces Omni no lo descarga y la conversación dice que la bandeja no los acepta.
- [ ] Dada una bandeja que solo acepta imágenes, cuando el visitante del widget elige un PDF, entonces el selector no lo ofrece y el servidor responde 415 si llega igual.
- [ ] `make check` en verde y el presupuesto inicial del panel sigue bajo 250 KB.

## 13. Rollout

- Sin feature flag: los adjuntos entran para todos los canales a la vez.
- **Compose de producción**: servicio `s3` (RustFS) con volumen propio y creación del bucket al arrancar; `scripts/init-env.sh` genera sus credenciales. S3 no se publica fuera de la red interna (P1). Con un S3 externo (AWS, R2, B2), basta con apuntar `S3_ENDPOINT` y no levantar el servicio.
- `config check` (0025) exige `S3_*` y comprueba el bucket al arrancar; si S3 no responde, la API arranca igual y las subidas dan 503.
- Dependencia nueva: AWS SDK for Go v2 (módulo `s3`), ya aceptada en ADR-0032; solo se importa en `internal/platform/storage`.
- Los mensajes de medio que entraron antes de esta spec no tienen archivo: siguen mostrando la tarjeta de hoy.
- Variable nueva `MAP_TILES_URL` (por defecto `https://tile.openstreetmap.org/{z}/{x}/{y}.png`); `scripts/init-env.sh` la deja con ese valor y la guía de self-hosting explica la política de uso de OpenStreetMap y cómo cambiar de servidor o quitar el mapa con `off`.
- Las bandejas existentes quedan aceptando todo menos comprimidos.
- Guía local `docs/guides/attachments/README.md` y filas nuevas en la guía de self-hosting (copia de seguridad del volumen de S3).

## 14. Clarificaciones

- **2026-12-17**: Diego aprobó las 8 recomendaciones de §15 tal como están.
- **2026-12-17**: Diego pidió sumar las ubicaciones con un mapa dentro del chat, y que sea un mapa gratuito. Decisión: teselas de OpenStreetMap sin clave, con el servidor configurable en `MAP_TILES_URL`, sin librería de mapas, y los enlaces a OpenStreetMap y Google Maps como extra (§5.12, §5.13, §9).
- **2026-12-17**: Diego pidió que el admin pueda elegir qué tipos de archivo acepta el chat, por ejemplo solo imágenes o sin ZIP. Diego eligió la propuesta de P9: por bandeja, comprimidos apagados por defecto, solo para lo que mandan los clientes (§5.14).

- **2026-12-18** (implementación): no existía una configuración pública del panel, así que `map_tiles_url`, el límite por archivo y si hay almacenamiento llegan en `GET /api/v1/attachments/settings` (permiso `conversations.read`) en vez de en una configuración general (§7).
- **2026-12-18** (implementación): `attachment_deletions` es una tabla global, sin `tenant_id`, para que el barrido borre también los archivos de una empresa eliminada; la escribe solo el trigger, que corre con el rol de quien borra el adjunto (sin `SECURITY DEFINER`).
- **2026-12-18** (implementación): el visitante del widget puede abrir lo que subió antes de enviarlo, para la vista previa; después, solo los archivos de su conversación que no sean notas (§7).

## 15. Preguntas abiertas

1. **Cómo viajan los archivos.** Chatwoot sube directo del navegador al almacenamiento con URL prefirmada, lo que obliga a publicar el S3 y configurar CORS.
   *Recomiendo* que subidas y descargas pasen por la API de Omni en streaming, con S3 interno, porque así una instalación propia no tiene que publicar ni proteger otro servicio. Si alguien configura `S3_PUBLIC_ENDPOINT` (AWS, R2), las descargas redirigen a una URL prefirmada de 5 minutos para ahorrar ancho de banda.
2. **Límite de tamaño.** Chatwoot usa 40 MB.
   *Recomiendo* 25 MB por archivo, configurable con `ATTACHMENTS_MAX_MB`, más los topes de cada canal al mandar. Cubre casi todo (fotos, PDF, audios) sin que un archivo enorme cargue la API.
3. **Tipos permitidos.**
   *Recomiendo* una lista cerrada (imagen, audio, vídeo, PDF, texto, CSV, Office, OpenDocument, ZIP), detectada por el contenido, y no servir nunca en línea HTML ni SVG. Dejo fuera RAR, 7z y PKCS12, que Chatwoot sí acepta, porque se usan poco y esconden más.
4. **Archivos por mensaje.** Chatwoot permite 15 y en WhatsApp manda solo el primero.
   *Recomiendo* hasta 10, y en WhatsApp un mensaje por archivo con el texto en el primero.
5. **Descarga de lo que entra.**
   *Recomiendo* un job aparte, con el adjunto visible como «Descargando archivo…», reintentos durante unas 6 horas y luego «No se pudo descargar» con el motivo. Meta borra los medios a los 30 días, así que descargarlos enseguida es lo seguro.
6. **Miniaturas.** Chatwoot genera miniaturas en el servidor.
   *Recomiendo* no procesar imágenes en el servidor en esta versión: el navegador muestra el original con carga diferida y tamaño máximo. Evita una dependencia que decodifica archivos de desconocidos.
7. **Antivirus.** Chatwoot no tiene.
   *Recomiendo* no tenerlo en esta versión, con las defensas de §5.9 (tipo por contenido, `nosniff`, `sandbox`, descarga forzada), y dejar un análisis con ClamAV como servicio opcional para más adelante.
8. **Qué queda para después.**
   *Recomiendo* dejar fuera la galería de archivos de la conversación y del contacto, las notas de voz grabadas en el panel y los adjuntos en respuestas guardadas y macros, cada uno en su spec cuando toque. Así esta spec ya deja ver y mandar archivos en todos los canales.
9. **Tipos de archivo que acepta el chat.** Chatwoot no lo permite configurar.
   *Recomiendo* que se elija por bandeja, no general ni por equipo, porque el archivo llega antes de que se asigne un equipo y cada canal tiene su uso. Casillas para imágenes, audio, vídeo, documentos y comprimidos, todas marcadas menos comprimidos. Solo para lo que mandan los clientes; los agentes siguen mandando cualquier tipo. Un archivo no aceptado de WhatsApp o Telegram no se descarga y deja una nota en la conversación.
