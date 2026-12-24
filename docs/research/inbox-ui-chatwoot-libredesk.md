# Bandeja: cómo la resuelven Chatwoot y libredesk

> Investigación para la spec 0039 (rediseño de la bandeja). Solo comportamiento y diseño: no se copia código.
> Chatwoot v4.21.0 (sin `enterprise/`), libredesk del fork `pdf3rn/libredesk` (fcdd4a9, 2026-12-23, AGPL-3.0) comparado con el original `abhinavxd/libredesk` (fe80a9d).
> Citas: `ruta @versión`.

## 1. Lista de conversaciones

| Aspecto | Chatwoot | libredesk | omni hoy |
|---|---|---|---|
| Fila | Avatar, nombre, inbox, hora relativa, vista previa, etiquetas, SLA (`components-next/Conversation/ConversationCard @v4.21.0`) | Avatar 40 px con iniciales o foto; nombre en negrita si hay no leídos; icono del canal, SLA compacto, prioridad, tiempo esperando con reloj de arena, hora relativa con la fecha completa en el tooltip; asunto (correo); vista previa con "escribiendo…" en cursiva y número de no leídos (`features/conversation/list/ConversationListItem.vue @fcdd4a9`) | Avatar con iniciales, icono del canal, nombre, prioridad, hora, vista previa con flecha si escribimos nosotros, etiquetas, SLA |
| Fila activa | Fondo | Fondo `accent` y una barra de 2 px a la izquierda en `primary` | Fondo `muted` (igual que la seleccionada) |
| Selección | Casilla al pasar el ratón | La casilla reemplaza al avatar al pasar el ratón | Casilla a la izquierda, visible al pasar el ratón |
| Menú contextual | Clic derecho con acciones | Clic derecho con acciones | No hay |
| Carga | Esqueletos | Esqueletos por fila (`ConversationListItemSkeleton.vue`) | Esqueletos |
| Vacío | Ilustración y texto | `ConversationEmptyList.vue` con texto | Texto |

## 2. Hilo

| Aspecto | Chatwoot | libredesk | omni hoy |
|---|---|---|---|
| Agrupación | Mensajes seguidos del mismo autor se agrupan (`groupWithNext`, `components-next/message/Message.vue @v4.21.0`) | Burbujas con avatar en el primero del grupo | Cada mensaje es una burbuja suelta |
| Separador de día | Sí | Sí | No |
| Eventos | Burbuja `Activity` en línea: asignado, estado, etiquetas (`bubbles/Activity.vue`) | `ActivityMessageBubble.vue` | Solo las líneas de automatizaciones (0031) |
| Nota interna | Fondo amarillo | Tinte `private` | Fondo distinto |
| Estado de entrega | Iconos (`MessageStatus.vue`) | Iconos | Iconos |
| Acciones sobre un mensaje | Menú: copiar, responder citando, traducir, crear respuesta predefinida, eliminar | Responder, copiar, editar (el fork añade edición y reacciones: `internal/conversation/message_edit.go`, `reactions.go`) | No hay |
| Correo | Tarjeta con remitente, destinatarios y el HTML aislado | `MessageEnvelope.vue` | Cabecera de correo y original en iframe (0035) |
| Asignarse | — | Aviso para tomarla (`AssignSelfNudge.vue`) | Botón "Tomar" en la cabecera |

## 3. Cuadro de respuesta

| Aspecto | Chatwoot | libredesk | omni hoy |
|---|---|---|---|
| Editor | ProseMirror con negrita, cursiva, listas, enlaces, código | TipTap con barra de formato (`ReplyBoxMenuBar.vue`); el fork añade respuestas rápidas con `/` (`QuickReplyList.vue`, `quickReplySuggestion.js`) | `textarea` sin formato; `/` para respuestas predefinidas (0024) |
| Modo | Pestañas Responder / Nota privada | Igual | Igual |
| Extras | Emoji, adjuntos, grabar audio, firma, IA (Captain), Cmd+Enter configurable | Emoji, adjuntos, IA (reescribir, resumir), copiloto en panel | Adjuntos, plantillas de WhatsApp, menciones |
| Borradores | Por conversación (guardados en el servidor) | Por conversación | No se guarda el texto: se pierde al cambiar de conversación |

## 4. Panel de la derecha

| Aspecto | Chatwoot | libredesk | omni hoy |
|---|---|---|---|
| Estructura | Acordeones: contacto, atributos, información de la conversación, conversaciones anteriores, participantes, macros, integraciones; el orden se puede cambiar arrastrando (`components-next/Accordion`, `DraggableReorderList`) | Secciones: contacto, atributos, conversaciones anteriores, visitas de páginas del chat web, copiloto | Contacto, atributos, notas; sin secciones plegables |

## 5. Sistema de diseño de libredesk (`frontend/DESIGN.md @fcdd4a9`)

- Tokens semánticos como shadcn, más `canvas` (fondo detrás de los paneles) y `private` (tinte de notas).
- Fuente Geist; en el fork se elige en `brand/brand.json`.
- Roles tipográficos: encabezado 16/24 600, subencabezado 14/20 600, descripción 14/20 400, diálogo 18/28 600.
- Ritmo de 4 px; grupos a 16, 24 o 32 px.
- Radios: `md` controles, `lg` tarjetas, `2xl` burbujas, `full` avatares.
- Sombras: `sm` tarjetas, `md` menús, `lg` diálogos.
- Botones de 36 px (`sm` 32, `xs` 28); iconos `size-4`.
- Fechas `28 Aug 2026, 3:46 AM`, con segundos y zona en el tooltip.
- Acciones al pasar el ratón también visibles con el foco del teclado.

## 6. Errores frecuentes de Chatwoot que la spec debe evitar

| Issue | Qué pasa | Cómo lo evita omni |
|---|---|---|
| chatwoot#10667 | El editor pierde el historial de deshacer tras algunas acciones | Deshacer y rehacer cubiertos por tests al insertar respuestas predefinidas, menciones e IA |
| chatwoot#10138, #15683 | Al abrir una conversación no baja al último mensaje o al primero sin leer | Ya resuelto en omni (PR #90); se mantiene con el hilo nuevo |
| chatwoot#13348 | Saltos de línea llegan a WhatsApp con barras invertidas | Conversión de Markdown por canal con tests por canal |
| chatwoot#15731 | URLs sueltas antes de un salto de línea se rompen | Tests del convertidor con URLs al final de línea |
| chatwoot#16069 | Una imagen en Markdown con URL rota lanza un error | El renderizador ignora URLs no válidas |
| chatwoot#9557 | El editor no muestra encabezados de Markdown | El editor solo ofrece lo que cada canal puede enviar |
| chatwoot#10286, #14644 | Audio que no suena en Safari o da 404 la primera vez | Reproductor nativo con el tipo correcto; prueba E2E con audio |
| chatwoot#16379 | Contador de no leídos con una conversación fantasma | El contador sale del servidor, no se suma en el cliente |
| chatwoot#14445 | Acciones internas marcan la conversación como no leída | Solo un mensaje entrante marca no leída (test) |
| chatwoot#8199 | No leído invisible en modo oscuro | Contraste comprobado en los dos temas |
