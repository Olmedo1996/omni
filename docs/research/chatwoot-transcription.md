# Chatwoot: transcripción de audios y lectura de imágenes

Referencia: Chatwoot v4.21.0. Solo comportamiento, visto en el panel, los textos, el modelo de
datos abierto y la documentación pública. La lógica vive en `enterprise/`, que no se lee.

## Qué hace

- **Transcripción de audios**: es parte de Captain, la IA de pago. Una sola casilla en los ajustes
  de la cuenta, «Transcribe Audio Messages»: transcribe de forma automática cada audio que se
  envía o se recibe y muestra el texto junto al mensaje.
- El texto se guarda en los metadatos del adjunto (`transcribed_text`). En la burbuja del audio se
  ve debajo del reproductor, cortado a 200 caracteres con «Show more» y «Show less».
- Cuando la IA lee una conversación (resumen, respuestas, Captain), un audio sin texto se presenta
  como «[Voice Message]» seguido de la transcripción, o «[Attachment]» si no hay.
- El modelo es fijo, de OpenAI («GPT Transcribe»), con un multiplicador de créditos de Captain. No
  se elige proveedor ni se ve el costo en dinero.
- **Imágenes**: no hay lectura de imágenes visible en el panel. Captain puede pasar imágenes al
  modelo cuando responde, pero no guarda ni muestra un texto de la imagen.

## Lo que falta o falla

- Todo o nada: transcribe todos los audios de todas las bandejas, también los que manda el equipo.
- No hay botón para transcribir un audio a mano, ni para reintentar uno que falló.
- No hay estado: si falla, el audio queda sin texto y nadie lo sabe.
- No se puede buscar por lo que dijo el audio.
- Solo un proveedor, sin precio por minuto ni límite de gasto propio.
- Sin lectura de comprobantes o capturas, que es lo que más llega por WhatsApp.

## Qué hace omni distinto (spec 0054)

- Proveedores propios de la 0040: OpenAI, Groq, Mistral o uno compatible para audio; cualquiera con
  visión para imágenes. Precio por minuto o por token, dentro del presupuesto del mes.
- Automático solo para lo que manda el cliente, por función y apagado de entrada; botón
  «Transcribir» o «Leer imagen» en cualquier archivo, y «Reintentar» si falló.
- Estado visible (en curso, listo, no se pudo) y el texto se puede buscar.
- El texto entra como dato citado en el resumen, el copiloto y el asistente, que así entiende las
  notas de voz.
