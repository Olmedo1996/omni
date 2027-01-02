# Archivos, imágenes y ubicaciones: cómo probarlo en local

> Estado en omni: spec 0029. Sin flag. Los archivos se guardan en S3: en desarrollo, el RustFS de `docker compose` (`make dev` lo levanta y crea el bucket `omni-attachments`).

Las conversaciones llevan archivos en las dos direcciones, en WhatsApp, Telegram y el chat web:

- **Lo que envía el cliente**: imágenes, audios, vídeos y documentos se descargan del canal y se ven en el hilo. Las imágenes se abren en grande con flechas entre las de la conversación; el resto, como tarjeta con nombre, tamaño y descarga. Mientras se descarga, la tarjeta dice «Descargando archivo…».
- **Lo que envía el equipo**: el clip del composer, arrastrar y soltar, o pegar una imagen. Hasta 10 archivos por mensaje, 25 MB cada uno por defecto (`ATTACHMENTS_MAX_MB`). El texto es opcional cuando hay archivos, y las notas internas también los llevan (nunca llegan al cliente).
- **Ubicaciones**: la que envía un cliente por WhatsApp o Telegram se ve como un mapa de OpenStreetMap con enlaces para abrirla en OpenStreetMap y en Google Maps.
- **Tipos por bandeja**: el administrador elige qué tipos acepta cada bandeja de sus clientes (los comprimidos vienen apagados). Lo que no acepta no se descarga: la conversación muestra un aviso.

## Paso 0 · Levantar todo

1. `make dev` (si ya lo tenías corriendo de antes, `docker compose up -d s3 s3-init` para el S3 nuevo).
2. Comprueba el S3: la consola de RustFS está en http://localhost:9001/rustfs/console/ (usuario `omni`, clave `omni-dev-secret`). Debe tener el bucket `omni-attachments`.
3. Entra con `dev@omni.local`.

Sin S3 corriendo, Omni arranca igual: subir un archivo responde «El almacenamiento no está disponible» y los entrantes quedan en «Descargando archivo…» hasta que vuelve.

## Paso 1 · Recibir archivos y ubicaciones (WhatsApp falso)

1. Sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) hasta tener la bandeja conectada al Meta falso (`make whatsapp-fake`).
2. Un cliente envía una imagen con texto, un PDF y un audio:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","file":"image","caption":"Así llegó la caja"}'
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","file":"document"}'
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","file":"audio"}'
   ```
   La imagen se ve en el hilo con su texto debajo; haz clic para verla en grande. El PDF y el audio son tarjetas con **Descargar**.
3. Una ubicación:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","latitude":-34.6037,"longitude":-58.3816,"place":"Obelisco","address":"Av. 9 de Julio s/n"}'
   ```
   Aparece el mapa con el nombre y la dirección, y los dos enlaces.
4. Un comprimido, que la bandeja no acepta por defecto:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","file":"archive"}'
   ```
   El hilo dice «El cliente envió un archivo comprimido y esta bandeja no los acepta.» y, para un administrador, el enlace **Cambiar los archivos que acepta**.

Con Telegram es igual con `make telegram-fake` y `localhost:9098/_fake/inbound` (`"from":5550001` es un número), con los mismos campos `file`, `caption`, `latitude`, `longitude`, `place` y `address`.

## Paso 2 · Enviar archivos desde el panel

1. Toma la conversación del paso 1.
2. Pulsa el clip, arrastra archivos sobre el composer o pega una captura (`Ctrl+V`). Cada archivo aparece como una pastilla mientras sube; la **X** lo quita.
3. Envía sin texto: llega un mensaje por archivo al cliente, el texto (si hay) va con el primero. `curl localhost:9099/_fake/sent` muestra lo que «recibió» WhatsApp.
4. **Límites del canal**: WhatsApp acepta imágenes de hasta 5 MB. Adjunta una foto de más de 5 MB junto a un texto: al enviar, solo esa pastilla queda marcada con «Este canal no puede enviar este archivo» y tu texto sigue en el composer. Quítala y envía.
5. **Nota interna**: cambia a nota, adjunta un archivo y envía. Se ve en el hilo con el fondo de nota y no aparece en `/_fake/sent`.

## Paso 3 · Tipos de archivo por bandeja

1. **Ajustes → Bandejas → (tu bandeja) → General → Archivos que acepta de los clientes**.
2. Marca **Comprimidos (ZIP)** y guarda. Repite el `curl` del comprimido del paso 1: ahora se descarga.
3. Desmarca **Imágenes** y envía otra imagen: queda el aviso en lugar de la imagen.

El equipo puede enviar cualquier tipo; esta opción solo filtra lo que llega de los clientes.

## Paso 4 · Chat web

1. Con la bandeja de chat web de la [guía del chat web](../webchat/README.md) y su sitio de prueba abierto.
2. El visitante tiene un clip junto al cuadro de texto. Adjunta una imagen y envía sin texto: el agente la ve en el hilo.
3. El agente responde con un PDF: el visitante lo ve como tarjeta y lo descarga. Las imágenes se ven en el chat; los audios y vídeos se descargan.
4. El clip solo ofrece los tipos que acepta la bandeja (paso 3).
5. **Ajustes → Bandejas → (chat web) → Apariencia → Permitir que los visitantes adjunten archivos**: desmárcalo y guarda. El clip desaparece del chat (recarga la página del sitio).

## Paso 5 · El mapa

`MAP_TILES_URL` es la plantilla de los mosaicos del mapa. Por defecto, la de OpenStreetMap (`https://tile.openstreetmap.org/{z}/{x}/{y}.png`), cuya política de uso pide poco tráfico: para una instalación con mucho uso, pon la de un proveedor propio (siempre `https://` con `{z}`, `{x}` y `{y}`). Con `MAP_TILES_URL=off` no se carga ningún mapa: la tarjeta muestra las coordenadas y los enlaces.

## Paso 6 · Notas de voz y emojis (spec 0084)

1. En la conversación del paso 1, junto al clip, toca el micrófono (**Grabar nota de voz**). El navegador pide permiso la primera vez; el micrófono solo funciona en `localhost` o con HTTPS.
2. Habla unos segundos y toca **Detener**. Aparece un reproductor para escucharla: **Adjuntar** la suma como una pastilla más, **Descartar** la tira.
3. Envía. `curl localhost:9099/_fake/sent` muestra un mensaje de tipo `audio` con un archivo `nota-de-voz-….ogg`: Chrome y Edge graban en WebM y omni lo pasa a Ogg antes de subirlo, sin perder calidad; Firefox ya graba en Ogg. En Telegram la misma nota llega como nota de voz (`sendVoice`). Safari graba en M4A, que WhatsApp también reproduce.
4. Toca la carita (**Emojis**): busca «gracias» o «corazón» (en español o inglés, con o sin tilde) y elige uno; entra donde estaba el cursor. Los que usas quedan en **Recientes**.

## Producción

El compose de producción trae su propio S3 (servicio `s3`, volumen `omni_s3data`) y `init-env.sh` genera su clave. La copia de seguridad de la base no incluye los archivos: la [guía de self-hosting](../self-hosting/README.md#5-copias-de-seguridad) dice cómo copiar el volumen y cómo usar un S3 externo (AWS, R2, B2) cambiando `S3_ENDPOINT`, `S3_REGION`, `S3_ACCESS_KEY`, `S3_SECRET_KEY` y `S3_BUCKET`.

## Problemas frecuentes

| Síntoma | Qué mirar |
|---|---|
| «El almacenamiento no está disponible» al subir | `docker compose ps s3` y `docker compose logs s3-init`. El bucket tiene que existir. |
| Un entrante se queda en «Descargando archivo…» | El worker reintenta: `docker compose logs worker` (o la salida de `make dev`). Si el S3 vuelve, se completa solo. |
| «No se pudo descargar el archivo» | El canal no entregó el archivo tras los reintentos (o venció en el proveedor). Pide al cliente que lo envíe de nuevo. |
| El mapa no se dibuja | `MAP_TILES_URL` vale `off`, o el navegador no llega al servidor de mosaicos. Los enlaces funcionan igual. |
