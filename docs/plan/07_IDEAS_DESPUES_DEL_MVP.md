# 07 · Ideas para después de lo actual (26 de diciembre de 2026)

Diego juntó ideas de otra conversación sobre lo que piden los equipos que usan Chatwoot. Este
documento las cruza con lo que omni ya tiene y propone un orden para después de terminar
Messenger e Instagram (spec 0051, segunda entrega).

Lo que esa conversación dice de Chatwoot (qué es pago, qué falta) son afirmaciones sin
verificar. Cada spec las comprueba en su análisis de Chatwoot, como siempre (solo
comportamiento, nunca código de `enterprise/`).

## 1. Lo que omni ya cubre

| Idea | Dónde está en omni |
|---|---|
| Borradores que no se pierden al cambiar de chat, lista y conversación con scroll propio | Rediseño de la bandeja (spec 0039) y arreglo de scroll (#90) |
| Reacciones con emoji | Spec 0045 (WhatsApp, Telegram, widget; Messenger e Instagram las reciben) |
| Unir contactos duplicados | Spec 0037: fusión manual con aviso de posible duplicado y deshacer |
| Respuestas automáticas por reglas, horarios y condiciones | Reglas de automatización (spec 0031) y horario de atención |
| Clasificación con IA | Acción «Clasificar con IA» en reglas (spec 0040) |
| Agente de IA que responde con la base de conocimiento (RAG) y deriva a una persona | Asistente de IA (spec 0048), base de conocimiento y copiloto (spec 0041) |
| Atributos propios, vistas guardadas y filtros | Spec 0038 |
| Mensaje que falla con aviso y reintento | Estados de entrega y reintento desde la conversación (spec 0003, 0020) |
| Plantillas de WhatsApp y ventana de 24 h | Spec 0020 |
| Instagram y Messenger por mensaje directo | Spec 0051 (primera entrega en main; la segunda en curso) |
| Seguridad que en otros lados se paga: inicio de sesión de empresa, dos pasos, llaves de acceso, registro de auditoría, SLA | Specs 0022, 0036, 0046, 0050 y 0034 |

## 2. Lo que está a medias

| Idea | Qué hay | Qué falta |
|---|---|---|
| Roles y permisos | Tres roles fijos: administrador, supervisor y agente | Roles propios con permisos sueltos (exportar contactos, borrar, ver bandejas) |
| Recordatorios y seguimientos | Posponer una conversación hasta una hora | Tareas por conversación, «recordarme mañana a las 10», «si no responde en 24 h» |
| Intención y sentimiento | Clasificar con IA en una regla | Sentimiento en tiempo real y prioridad automática en la bandeja |
| Agente de IA con memoria y acciones | Responde con la base de conocimiento | Recordar datos del cliente entre conversaciones y ejecutar acciones (consultar stock, agendar) |
| Unificación de contactos | Aviso de duplicado y fusión manual | Unión automática segura por teléfono o correo verificado, con pestañas por canal en el perfil |
| Mensajes interactivos de WhatsApp | Se reciben las respuestas a botones y listas | Enviar listas, botones y WhatsApp Flows desde omni |
| Citar un mensaje | El correo responde en el mismo hilo | Responder citando un mensaje concreto en chat, con vista previa |
| Identificador único de WhatsApp | El contacto se guarda por el `wa_id` | Revisar los cambios de Meta sobre identificadores y nombres de usuario cuando se hagan (sin verificar) |

## 3. Lo nuevo

| Idea | Qué es |
|---|---|
| Campos obligatorios al resolver | No dejar resolver sin el motivo, el documento o el resultado de la venta |
| Transcripción de audios y lectura de imágenes | Texto bajo la nota de voz y datos de un comprobante bajo la foto, con IA |
| Editar y borrar mensajes enviados | En los canales que lo permiten (Telegram, widget, WhatsApp) |
| Campañas segmentadas | Envíos por WhatsApp (plantillas) o correo a contactos filtrados por etiquetas y atributos, con lecturas y respuestas, baja y consentimiento |
| Embudo de ventas (Kanban) | Etapas por conversación o contacto, con valor estimado y fecha de cierre |
| Comentarios de Instagram y Facebook | Responder comentarios públicos y mandar un mensaje privado desde el comentario |
| Constructor visual de flujos | Bloques de mensajes, botones, horarios, etiquetas, IA y llamadas a APIs externas |
| Ocultar datos sensibles | Tapar números de tarjeta, contraseñas y documentos en el historial |
| Catálogo y links de pago | Panel con productos, total y envío del resumen o link de pago al chat |
| Voz y llamadas | Llamadas desde el panel (VoIP, SIP, llamadas de WhatsApp), grabación y desvío por horario |

## 4. Orden sugerido

Primero lo pequeño que se apoya en lo que ya existe, después lo grande. Cada punto es una spec
propia con su análisis de Chatwoot.

1. **Seguimientos y recordatorios:** tareas por conversación y el evento de regla «sin respuesta en X horas».
2. **Campos obligatorios al resolver:** extiende los atributos de la spec 0038.
3. **Transcripción de audios y lectura de imágenes con IA:** usa los proveedores de la spec 0040.
4. **Citar, editar y borrar mensajes** en los canales que lo permiten.
5. **Roles propios con permisos.**
6. **Sentimiento e intención con prioridad automática.**
7. **Campañas segmentadas** (WhatsApp y correo), con baja y consentimiento.
8. **Embudo de ventas Kanban** (CRM ligero).
9. **Comentarios de Instagram y Facebook** con mensaje privado (continúa la spec 0051).
10. **Mensajes interactivos de WhatsApp y constructor visual de flujos.**
11. **Agente de IA con memoria y acciones.**
12. **Unificación automática de contactos** con reglas seguras.
13. **Ocultar datos sensibles.**
14. **Catálogo y links de pago.**
15. **Voz y llamadas:** es lo más grande y depende de proveedores; va al final.

El alojamiento sigue en pausa: nada de esto necesita servidor para desarrollarse y probarse en
local.
