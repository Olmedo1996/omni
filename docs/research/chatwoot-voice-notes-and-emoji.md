# Chatwoot: notas de voz y emojis en el editor (spec 0084)

Chatwoot v4.21.0, sin `enterprise/`. Solo comportamiento y diseño.

## Notas de voz
- El editor (`dashboard/components/widgets/conversation/ReplyBox.vue`) muestra el grabador fuera de las notas
  privadas y solo donde hay adjuntos.
- Graba con `wavesurfer.js` y su complemento de grabación, con forma de onda
  (`WootWriter/AudioRecorder.vue`).
- El formato depende del canal: Ogg para WhatsApp Cloud, MP3 para otros WhatsApp, Telegram y API, WAV para el resto.
  Para MP3 decodifica el audio y lo codifica con `lamejs` en el navegador; para Ogg reescribe WebM a Ogg
  (`WootWriter/utils/audioConversionUtils.js`).
- Al terminar, la grabación queda como un adjunto marcado como nota de voz.

## Emojis
- Selector propio con una lista de todos los emojis por grupo (`shared/components/emoji/emojisGroup.json`, unos
  170 KB) y nombres en inglés.

| Problema en Chatwoot | En Omni |
|---|---|
| `lamejs` y `wavesurfer.js` pesan y la conversión a MP3 corre en el hilo de la página: una nota larga la congela. | Solo se reescribe el contenedor, sin decodificar; unos KB de código propio, cargado al abrir. |
| Notas privadas sin grabador. | También en notas. |
| MP3 para Telegram: llega como archivo de audio, no como nota de voz. | Ogg con Opus: Telegram la muestra como nota de voz. |
| Lista de emojis de 170 KB con nombres en inglés. | Unos 300 emojis elegidos, con palabras en español e inglés y búsqueda sin tildes. |
