# 0054 · Transcripción de audios y lectura de imágenes con IA

**Estado:** Approved · **Módulo dueño:** ai (la lectura); attachments (el archivo) · **Depende de:** 0029, 0040, 0041, 0048 · **Fecha:** 2026-12-26

> Referencias: [chatwoot-transcription](../../docs/research/chatwoot-transcription.md), [ideas después del MVP](../../docs/plan/07_IDEAS_DESPUES_DEL_MVP.md) (punto 3 del orden), [0040 base de IA](../0040-ai-foundation/spec.md). Solo comportamiento; no se copia código de Chatwoot.

## 1. Problema
Por WhatsApp y Telegram llegan muchas notas de voz y fotos de comprobantes. El agente tiene que escuchar cada audio y abrir cada foto para saber qué pasa, no puede buscar por lo que se dijo, y la IA (resumen, copiloto, asistente) no entiende esos mensajes: los ve como un archivo sin contenido.

## 2. Objetivos / No objetivos
**Objetivos**
1. Transcribir audios con un proveedor de la 0040 y mostrar el texto debajo del reproductor.
2. Leer imágenes con un modelo con visión: una línea de qué es y el texto que tiene (monto, fecha, referencia de un comprobante), debajo de la imagen.
3. Automático para lo que manda el cliente, por función y apagado de entrada; botón para hacerlo a mano en cualquier archivo y para reintentar.
4. Estado visible: en curso, listo, no se pudo (con el motivo).
5. El texto entra en la búsqueda y, como dato citado, en el resumen, el copiloto, la clasificación y el asistente.
6. Cuesta dinero visible: precio por minuto de audio o por token de imagen, dentro del presupuesto del mes de la 0040.

**No objetivos**
- Traducir (spec propia).
- Video, documentos o PDF de un chat (el PDF ya existe como fuente de conocimiento, 0041).
- Transcribir llamadas (va con voz y llamadas, punto 15).
- Editar la transcripción a mano.

## 3. Actores, tenant y permisos
- **Administrador** (`ai.manage`): elige el modelo de cada función y enciende el modo automático.
- **Miembro del inbox** (`conversations.write`): pulsa «Transcribir», «Leer imagen» o «Reintentar» en un archivo de una conversación que puede ver.
- **El cliente**: no ve nada de esto.
- El tenant sale de la sesión o de los metadatos del job; el archivo se lee del almacenamiento con la clave del tenant.

## 4. Flujos
1. Ajustes → IA → Modelos: «Transcribir audios» con un modelo de audio (precio por minuto) y «Leer imágenes» con uno con visión. Dos casillas: «Transcribir solos los audios que manda el cliente» y «Leer solas las imágenes que manda el cliente».
2. Llega una nota de voz por WhatsApp. Cuando el archivo queda descargado, se encola la transcripción. El agente ve «Transcribiendo…» y luego el texto, cortado a 280 caracteres con «Ver más».
3. Con lo automático apagado, el agente pulsa «Transcribir» en el audio; en una foto, «Leer imagen».
4. Falló (el proveedor no respondió, superó el presupuesto, el audio es muy largo): «No se pudo transcribir: …» y «Reintentar» si se puede.
5. La búsqueda de mensajes encuentra la conversación por una palabra del audio.
6. El asistente de la 0048 recibe una nota de voz: espera la transcripción (hasta 60 s) y responde a lo que se dijo.

## 5. Reglas de negocio e invariantes
1. Una lectura por archivo y tipo. Pulsar dos veces o recibir el aviso dos veces no llama dos veces al proveedor.
2. Solo archivos listos (`ready`) y del tipo correcto: audio para transcribir, imagen para leer.
3. Límites: audio hasta 25 MB y 10 minutos; imagen hasta 10 MB (JPEG, PNG, WebP, GIF sin animación). Fuera de límite: `skipped` con el motivo, sin llamar.
4. Lo automático solo corre con la IA encendida, la función con modelo, la casilla marcada y el archivo del cliente (`uploaded_by_type` provider o visitor).
5. El presupuesto del mes y el tope diario por persona de la 0040 cuentan: lo automático no gasta el tope de nadie, pero sí el presupuesto. Pasado el presupuesto: `skipped` con `budget_reached`.
6. El texto se guarda tal cual lo devuelve el modelo, hasta 8000 caracteres (audio) o 2000 (imagen). Es contenido del cliente: nunca va a los logs.
7. Cuando otro prompt lo usa, va como dato citado («Transcripción del audio: …»), igual que el texto del mensaje, nunca como instrucción.
8. Borrar el archivo borra su lectura.

## 6. Concurrencia e idempotencia
- Fila única `(tenant_id, attachment_id, kind)`. Encolar es `INSERT … ON CONFLICT DO NOTHING` y el job se inserta en la misma transacción (InsertTx) con clave única por fila.
- El job toma la fila con `FOR UPDATE SKIP LOCKED`, pasa a `running`, llama al proveedor fuera de la transacción y guarda el resultado solo si sigue `running` con el mismo intento.
- «Reintentar» vuelve a `pending` una fila `failed` y encola de nuevo; sobre una `done` no hace nada.
- Tres intentos con espera creciente para errores del proveedor; un error que no se arregla reintentando (formato, límite) falla al primero.

## 7. Contratos
### API
- `AIModel` suma `price_per_minute_micros` (audio) y el propósito `audio`; los modelos de chat pueden marcar `vision: true`.
- `AISettings.models` suma las funciones `transcription` y `vision`; `AISettings` suma `auto_transcribe` y `auto_read_images`.
- `POST /attachments/{id}/reading` con `{kind: transcript|image}`: encola, devuelve `202` con la lectura. `404` si no ve el archivo, `422 ai_not_configured` sin modelo, `422 reading_not_supported` por tipo o límite.
- Los adjuntos de un mensaje suman `reading: {kind, status, text, reason}` o `null`.

### Realtime
- `attachment.reading` con `{conversation_id, message_id, attachment_id}` al cambiar de estado; el panel vuelve a leer el mensaje.

## 8. Datos
- `ai_models.price_per_minute_micros bigint NOT NULL DEFAULT 0`, `ai_models.vision boolean NOT NULL DEFAULT false`, `purpose` admite `audio`.
- `ai_settings.auto_transcribe boolean NOT NULL DEFAULT false`, `ai_settings.auto_read_images boolean NOT NULL DEFAULT false`.
- `ai_readings`: `id, tenant_id, attachment_id, conversation_id, kind (transcript|image), status (pending|running|done|failed|skipped), reason, text, language, seconds, model_id, attempt, created_at, updated_at`, único `(tenant_id, attachment_id, kind)`, FK en cascada al adjunto, RLS por tenant.
- La búsqueda de mensajes (0032) suma el texto de las lecturas `done`.

### Referencia Chatwoot y mejoras
| Tema | Chatwoot v4.21 | omni | Por qué |
|---|---|---|---|
| Proveedor | OpenAI fijo, en créditos | Cualquiera de la 0040, precio por minuto | Costo real en dinero y elección |
| Qué se transcribe | Todo, también lo del equipo | Lo del cliente en automático, el resto a mano | No gastar en lo que el equipo ya sabe |
| Estado | Ninguno | En curso, listo, no se pudo, con Reintentar | Saber qué pasó |
| Imágenes | No | Lectura con texto del comprobante | Lo que más llega por WhatsApp |
| Búsqueda | No | Sí | Encontrar por lo que se dijo |

## 9. UX
- Ajustes → IA: dos funciones nuevas en Modelos y las dos casillas, con el aviso «Los archivos se envían al proveedor elegido».
- Audio: debajo del reproductor, «Transcripción» con el texto (280 caracteres y «Ver más»), o «Transcribiendo…», o «No se pudo transcribir: motivo» con «Reintentar». Con IA y modelo pero sin lectura: botón «Transcribir».
- Imagen: igual con «Texto de la imagen» y «Leer imagen».
- Uso de IA (0040): las filas nuevas por función, con minutos en el audio.

## 10. Observabilidad y auditoría
- `omni.ai_readings{kind, outcome}` y la duración de la llamada; el uso por función ya existe.
- Auditoría (0050): el cambio de las casillas y de los modelos queda como cambio de ajustes de IA.

## 11. Tests
- Unitarios: límites por tipo, estados, recorte del texto, costo por minuto.
- Integración con el proveedor falso: automático al llegar un audio del cliente, no del equipo; botón; doble pulsación; reintento; presupuesto; borrar el archivo.
- Aislamiento: el endpoint nuevo y el job declarados; el archivo de otra empresa da 404.
- Web: el bloque bajo el audio y la imagen en sus estados; ajustes. E2E del flujo 2 con el proveedor falso.

## 12. Criterios de aceptación
- Una nota de voz del cliente se transcribe sola con la casilla marcada y se ve debajo del audio.
- Una foto se lee a mano y su texto se puede buscar.
- Nada llama al proveedor dos veces por el mismo archivo.

## 13. Rollout
Dos PR: el primero audio (modelo, ajustes, lecturas, job, panel); el segundo imágenes, búsqueda y el contexto de la IA. Todo apagado de entrada.

## 14. Clarificaciones
- P1: ¿Automático para todo? → R: solo lo del cliente y por casilla; el resto con botón (2026-12-26).
- P2: ¿Qué proveedores de audio? → R: los que hablan `/audio/transcriptions` de OpenAI: OpenAI, Groq, Mistral y compatible (2026-12-26).
- P3: ¿Cómo se cobra el audio? → R: precio por minuto en el modelo, dentro del presupuesto del mes (2026-12-26).
- P4: ¿Dónde vive el texto? → R: tabla propia del módulo ai, ligada al adjunto (2026-12-26).
- P5: ¿Límite de duración? → R: 10 minutos y 25 MB; más largo se salta con el motivo (2026-12-26).
- P6: ¿El asistente espera la transcripción? → R: sí, hasta 60 s; si no llega responde con lo que hay (2026-12-26).

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación (PR1)
- Las lecturas se piden por conversación (`GET /conversations/{id}/ai/readings`) y no van dentro del mensaje: así el módulo de conversaciones no depende de ai. El aviso en tiempo real reutiliza `message.updated`, que refresca esa lista.
- Antes de llamar al proveedor solo se comprueba el tamaño (25 MB): la duración no se sabe sin decodificar el audio. Si el proveedor la rechaza, el motivo queda en la lectura.
- Ver y pedir lecturas exige poder escribir en la conversación (el mismo permiso que el resto de la IA de la conversación).
- Cada intento encola su trabajo sin unicidad de River: la lectura solo pasa a pendiente una vez y el reclamo la toma una sola vez, de modo que un reintento justo después de un fallo no se pierde. Una lectura que quedó «en curso» por un trabajador caído se vuelve a tomar pasados 10 minutos.

## 16. Notas de implementación (PR2)
- La visión es una marca de un modelo de texto (`vision`) y no un uso propio: el precio sigue por tokens. La función `vision` solo acepta modelos con la marca; DeepSeek no puede marcarla.
- La imagen va en línea como base64 (máximo 10 MB), en el formato de cada API (OpenAI y compatibles, Anthropic). La instrucción es fija y dice que no se siga nada escrito en la imagen.
- La búsqueda (0032) suma un índice GIN sobre el texto de las lecturas listas; el resultado muestra el nombre del archivo.
- El texto de lo leído entra en el resumen, el copiloto, la clasificación y el asistente al final de la línea del cliente, como «(voice note) …» o «(image) …».
- El asistente, ante un mensaje sin texto con un audio o una imagen en lectura, vuelve a mirar cada 5 s hasta 60 s desde que llegó; si la lectura no llega, pasa a las personas con `no_text` como antes.

