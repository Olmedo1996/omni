# 0039 · Rediseño de la bandeja

**Estado:** Draft · **Módulo dueño:** web (conversations), con cambios pequeños en conversations y channels · **Fecha:** 2026-12-24

## 1. Problema
La bandeja funciona, pero se ve simple al lado de Chatwoot y libredesk ([investigación](../../docs/research/inbox-ui-chatwoot-libredesk.md)):

- El cuadro de respuesta es un `textarea`: no hay negrita, listas ni enlaces, y el texto escrito se pierde al cambiar de conversación.
- El hilo muestra cada mensaje suelto: sin separadores de día, sin agrupar mensajes seguidos del mismo autor y sin los eventos de la conversación (asignada, resuelta, etiquetas).
- Las filas de la lista no marcan bien la conversación abierta, no muestran cuántos mensajes faltan leer ni cuánto lleva esperando el cliente, y no tienen menú contextual.
- El panel de la derecha no tiene secciones plegables ni conversaciones anteriores del contacto.
- La IA (spec 0040) necesita un lugar en el cuadro de respuesta y en el panel; conviene que ese lugar exista antes.

Diego pidió (2026-12-24) un diseño como libredesk (fork `pdf3rn/libredesk`) con lo mejor de Chatwoot, sin repetir sus errores frecuentes.

## 2. Objetivos / No objetivos

### Objetivos
1. **Sistema visual:** fondo `canvas` detrás de los paneles, roles tipográficos, ritmo de 4 px, radios y sombras como en `DESIGN.md` de libredesk, en claro y oscuro.
2. **Lista:** fila activa con barra a la izquierda, número de no leídos, tiempo esperando, "escribiendo…" en la vista previa, asunto en correo, menú contextual con las acciones de la fila y la casilla de selección en el lugar del avatar.
3. **Hilo:** separadores de día fijos al hacer scroll, mensajes agrupados por autor (5 minutos), avatar en el primero del grupo, eventos de la conversación en línea, notas internas con su tinte, acciones al pasar el ratón (copiar, citar, guardar como respuesta predefinida).
4. **Cuadro de respuesta:** editor con formato (negrita, cursiva, tachado, código, listas, enlaces), limitado a lo que el canal puede enviar; borrador por conversación; barra con adjuntos, emoji, respuestas predefinidas y un hueco para la IA.
5. **Panel:** secciones plegables (contacto, atributos, conversación, conversaciones anteriores, participantes, notas) cuyo estado se recuerda por persona.
6. **Estados:** vacío, cargando, error y sin conexión con el mismo diseño en todas las pantallas de la bandeja.
7. **Formato por canal en el servidor:** el mensaje se guarda en Markdown y se convierte al enviar (WhatsApp, Telegram, correo, chat web).

### No objetivos
- Funciones de IA (spec 0040), reacciones, edición o borrado de mensajes enviados, mensajes programados, grabar audio, traducción.
- Reordenar las secciones del panel arrastrando (Chatwoot lo permite; se deja para después).
- Rediseñar ajustes, informes o contactos: solo la bandeja. Los tokens nuevos sí se aplican a toda la app.
- Densidad configurable (compacta/cómoda).

## 3. Actores, tenant y permisos
Sin permisos nuevos. Cada acción del menú contextual y del hilo usa el permiso que ya tiene (tomar, asignar, resolver, etiquetar, crear respuesta predefinida). Si la persona no lo tiene, la acción no aparece. Las conversaciones anteriores del contacto muestran solo las de inboxes que la persona ve (misma regla que la lista).

## 4. Flujos

### Principal
1. El agente abre la bandeja: la lista muestra la fila abierta con la barra y el fondo `accent`; las no leídas en negrita con su número.
2. Abre una conversación: el hilo baja al primer mensaje sin leer o al último (como hoy), con los días separados y los eventos en línea.
3. Escribe con formato; la barra solo ofrece lo que admite el canal. Cambia de conversación y vuelve: el borrador sigue ahí.
4. Envía: el servidor guarda el Markdown y el job de envío lo convierte al formato del canal.
5. En el panel, pliega "Atributos" y abre "Conversaciones anteriores"; la próxima vez lo encuentra igual.

### Alternativos y de fallo
- Canal sin formato (SMS en el futuro, simulador en texto): la barra de formato no aparece y se envía texto plano.
- Pegar texto con formato desde otra página: se conserva solo lo que el canal admite; el resto queda como texto.
- Sin conexión: el borrador sigue guardado en el navegador; el envío espera como hoy.
- Evento de una conversación que la persona ya no puede ver (cambio de inbox): no se muestra.

## 5. Reglas de negocio e invariantes
- El cuerpo del mensaje se guarda siempre en Markdown limitado (negrita, cursiva, tachado, código en línea, bloque de código, listas, enlaces). Nada de HTML del cliente.
- La conversión por canal vive en el servidor y es determinista: el mismo Markdown produce siempre el mismo texto.
- Solo un mensaje entrante marca la conversación como no leída; asignar, etiquetar o resolver no (evita chatwoot#14445).
- El número de no leídos sale del servidor (`unread_count`), nunca de sumar en el cliente (evita chatwoot#16379).
- Los eventos del hilo nunca muestran contenido de mensajes ni datos que la persona no podría ver en la conversación.
- El borrador guarda solo texto y la lista de adjuntos ya subidos; vive en el navegador de esa persona y se borra al enviar.

## 6. Concurrencia e idempotencia
- El envío conserva el `client_message_id` del borrador (0012): enviar dos veces el mismo borrador produce un mensaje.
- `unread_count` se actualiza en la misma transacción que crea el mensaje entrante o marca leído; no hay contador aparte que pueda desfasarse.
- Dos pestañas con el mismo borrador: gana la última escritura en el navegador; no hay estado en el servidor.

## 7. Contratos
- `Conversation` gana `unread_count` (entero) y `waiting_since` (fecha o null: desde el primer mensaje entrante sin respuesta).
- `GET /api/v1/conversations/{id}/events` ya existe (0011); el hilo lo usa paginado junto a los mensajes.
- `GET /api/v1/contacts/{id}/conversations` (nuevo): conversaciones del contacto visibles para la persona, paginadas, más recientes primero.
- Mensajes: `body` sigue siendo texto; se documenta que es Markdown limitado. Sin cambios de forma.
- Realtime: `conversation.updated` lleva `unread_count` y `waiting_since`.

## 8. Datos
- `conversations.unread_count int NOT NULL DEFAULT 0` y `conversations.waiting_since timestamptz NULL`, con backfill desde `messages` en la migración (por lotes, por tenant).
- Sin tablas nuevas.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot @v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Formato | ProseMirror en el cliente; cada canal lo interpreta | Markdown limitado guardado, conversión en el servidor por canal | Evita los saltos de línea rotos en WhatsApp (chatwoot#13348) y las URLs rotas (chatwoot#15731) |
| No leídos | Calculado y sumado en el cliente | `unread_count` en la fila, en la misma transacción | Evita el contador fantasma (chatwoot#16379) |
| Eventos | Mensajes de tipo `activity` guardados como mensajes | Eventos de la conversación (0011) mostrados en el hilo | Los eventos no se mezclan con los mensajes ni cuentan como actividad del cliente |
| Borrador | Guardado en el servidor | En el navegador | Sin carga ni datos extra en el servidor; Chatwoot deja borradores sin caducar (chatwoot#16263) |

## 9. UX
- **Lista:** fila de 3 líneas como máximo (nombre e indicadores; asunto en correo; vista previa y no leídos). Fila activa con barra `primary` de 2 px. Casilla en el lugar del avatar al pasar el ratón o con selección activa. Clic derecho o tecla de menú abre las acciones de la fila.
- **Hilo:** separador de día fijo arriba al hacer scroll ("Hoy", "Ayer", fecha). Grupo por autor si pasan menos de 5 minutos. Hora en cada burbuja, fecha completa en el tooltip. Eventos como una línea centrada pequeña con icono. Acciones al pasar el ratón y con el foco del teclado.
- **Cuadro de respuesta:** pestañas Responder / Nota. Barra de formato que aparece al seleccionar texto o con el botón "Aa". Atajos: Ctrl/Cmd+B, I, K, Shift+X; Enter envía y Shift+Enter salta línea (como hoy). Deshacer funciona después de insertar una respuesta predefinida o una mención (evita chatwoot#10667).
- **Panel:** secciones con encabezado plegable; estado guardado en el navegador por persona.
- **Vacío y error:** ilustración simple con icono de `lucide`, una frase y una acción.
- Accesibilidad: AA en los dos temas, foco visible, sin animaciones con movimiento reducido (como 0006).
- Todo el texto en es/en.

## 10. Observabilidad y auditoría
- Métrica `messages_format_conversions_total{channel,result}` en el envío (ok o fallback a texto plano).
- Log de aviso cuando la conversión cae a texto plano, sin el contenido.
- Sin auditoría nueva.

## 11. Tests
- **Unitarios (Go):** conversión de Markdown por canal con casos de saltos de línea, URLs al final de línea, listas anidadas, código y caracteres especiales de Telegram y WhatsApp.
- **Unitarios (web):** agrupación por autor y día, separadores, borrador por conversación, barra de formato según el canal, deshacer tras insertar.
- **Integración:** `unread_count` y `waiting_since` correctos con entrantes, salientes, notas y acciones internas; backfill de la migración.
- **Aislamiento:** conversaciones anteriores de otro tenant o de un inbox no visible no aparecen.
- **E2E:** escribir con negrita y lista en WhatsApp del simulador y ver el formato convertido; borrador que sobrevive al cambio de conversación; menú contextual que resuelve; audio que suena.

## 12. Criterios de aceptación
- [ ] Dado un mensaje con saltos de línea y negrita, cuando se envía por WhatsApp, entonces llega con `*negrita*` y saltos reales, sin barras invertidas.
- [ ] Dado un agente que asigna o etiqueta una conversación leída, entonces sigue leída.
- [ ] Dado un borrador escrito en una conversación, cuando el agente abre otra y vuelve, entonces el borrador sigue ahí.
- [ ] Dado un hilo de tres días, entonces hay tres separadores y los eventos aparecen en su lugar.
- [ ] Dado un texto con una respuesta predefinida insertada, cuando el agente pulsa deshacer, entonces se quita la inserción y el resto queda.
- [ ] El paquete inicial respeta el límite que fije la pregunta 1.

## 13. Rollout
- Una migración con backfill por lotes.
- Sin feature flag: el rediseño reemplaza la bandeja actual.
- Se implementa en varios PR: tokens y lista; hilo; cuadro de respuesta con conversión por canal; panel y estados.

## 14. Clarificaciones
- P: ¿Referencia de diseño? → R: libredesk del fork `pdf3rn/libredesk` y lo mejor de Chatwoot, sin sus errores frecuentes (Diego, 2026-12-24).
- P: ¿Orden? → R: rediseño de la bandeja antes que la IA (Diego, 2026-12-24).

## 15. Preguntas abiertas
1. **Límite del paquete inicial.** Está en 250,0 KB con 43 bytes libres. Recomiendo subirlo a 300 KB con una ADR y cargar el editor con formato solo al abrir una conversación. Alternativa: mantener 250 KB y mover más pantallas a carga diferida.
2. **Librería del editor.** Recomiendo Lexical (MIT, de Meta, unos 30 KB comprimido con lo que usamos). Alternativas: TipTap/ProseMirror como libredesk y Chatwoot (unos 90 KB), o seguir con `textarea` y una barra que inserta Markdown (0 KB, pero sin vista con formato). Necesita ADR.
3. **Formato guardado.** Recomiendo Markdown limitado y conversión en el servidor por canal. Alternativa: guardar HTML como libredesk.
4. **Fuente.** Recomiendo Geist servida por nosotros (archivo aparte, no cuenta en el paquete JS), como libredesk. Alternativa: seguir con la fuente del sistema.
5. **Avatares.** Recomiendo iniciales con un color estable por contacto, y la foto de Telegram cuando el bot puede leerla. Sin Gravatar, porque manda el correo del cliente a un tercero.
6. **Eventos en el hilo.** Recomiendo mostrarlos todos en una línea pequeña, con un interruptor "Mostrar actividad" en el menú del hilo. Alternativa: solo asignación y estado.
7. **Acciones sobre un mensaje.** Recomiendo copiar, citar (responder a ese mensaje en WhatsApp y Telegram, que lo admiten) y guardar como respuesta predefinida. Editar, borrar y reaccionar quedan para la spec de reacciones.
8. **Borradores.** Recomiendo guardarlos en el navegador por persona y conversación, durante 7 días. Alternativa: en el servidor para verlos en otro dispositivo.
