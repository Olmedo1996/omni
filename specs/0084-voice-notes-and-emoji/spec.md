# 0084 · Notas de voz y emojis en el editor

**Estado:** Approved · **Módulo dueño:** conversations (web) · **Depende de:** 0029 · **Fecha:** 2027-01-02

## 1. Problema
En WhatsApp y Telegram los clientes hablan con notas de voz y emojis. El editor de omni no graba audio ni tiene
emojis: el agente graba en otra app y adjunta el archivo, o copia el emoji de otro lado. Chatwoot tiene las dos cosas
([investigación](../../docs/research/chatwoot-voice-notes-and-emoji.md)), con problemas que evitamos. Diego eligió
esta mejora tercera de las cuatro previas al rediseño (2027-01-02).

## 2. Objetivos / No objetivos
**Objetivos**
1. Grabar una nota de voz desde el editor, escucharla y adjuntarla como un archivo más, en mensajes y notas.
2. Que llegue como audio a WhatsApp y como nota de voz a Telegram desde cualquier navegador común.
3. Un selector de emojis con búsqueda en español e inglés y los usados últimamente.
4. Nada de esto en la carga inicial del panel ni librerías nuevas.

**No objetivos**
- Forma de onda, pausa y continuación de la grabación.
- Emojis en el chat web del cliente (widget) y reacciones con el selector (ya tienen las suyas).
- Todo Unicode: una lista elegida de unos 300 emojis.

## 3. Actores, tenant y permisos
Los del envío de archivos (0029): `conversations.write`, y la bandeja debe aceptar audio. Todo corre en el
navegador; el backend recibe un archivo como cualquier otro.

## 4. Flujos
1. Micrófono → el navegador pide permiso → **Grabando 0:07** con **Detener** y **Descartar**.
2. **Detener** → reproductor → **Adjuntar** la sube como pastilla → **Enviar**.
3. Carita → búsqueda o grupo → el emoji entra donde estaba el cursor; Escape cierra.

## 5. Reglas
1. Formato: Ogg con Opus si el navegador lo graba (Firefox); si graba WebM con Opus (Chrome, Edge), omni reescribe el
   contenedor a Ogg sin decodificar; si graba MP4 (Safari), va como `.m4a`.
2. Nombre `nota-de-voz-AAAAMMDD-M-SS.ogg` (o `.m4a`).
3. Máximo 15 minutos: la grabación se detiene sola.
4. El micrófono solo aparece donde hay adjuntos, sin opciones en el mensaje y si el navegador puede grabar.
5. Salir de la conversación durante la grabación la descarta y libera el micrófono.
6. Los límites de tamaño y tipo del canal (0029) valen igual: una nota que el canal no toma se marca en su pastilla.
7. Emojis recientes: 16, en el navegador (`localStorage`).

## 6. Concurrencia e idempotencia
No aplica: la nota es un archivo subido con el flujo de 0029.

## 7. Contratos
Sin cambios de API.

## 8. Datos
Sin cambios.

## 9. UX
Micrófono y carita a la izquierda, junto al clip. La barra de grabación y el selector aparecen dentro del editor; el
selector y su lista se cargan al abrirlo.

## 10. Observabilidad y auditoría
La de los adjuntos.

## 11. Tests
- Conversión: lectura de WebM con segmento y clúster de tamaño desconocido, páginas Ogg con su CRC, tiempo
  (granule) y paquetes; Ogg sin cambios; otros formatos sin convertir.
- Emojis: búsqueda en dos idiomas sin tildes, grupos sin repetidos, recientes.
- Editor: insertar un emoji en el cursor, barra de grabación, nombre del archivo.

## 12. Criterios de aceptación
Los del §11 en verde; `make check` en verde con la carga inicial del panel por debajo del límite.

## 13. Rollout
Sin flag.

## 14. Clarificaciones
- Reescribir el contenedor en vez de convertir a MP3 como Chatwoot: no pierde calidad, no congela la página en notas
  largas, pesa unos pocos KB de código y Telegram la muestra como nota de voz.

## 15. Preguntas abiertas
Ninguna: decididas con la mejor opción según la regla de Diego de seguir sin preguntar entre partes.

## 16. Notas de implementación
- `shared/media/ogg-opus.ts` es puro (bytes a bytes) para poder probarlo sin navegador.
- Instagram y Messenger pueden no tomar Ogg: el canal lo dice en la pastilla, como con cualquier archivo.
