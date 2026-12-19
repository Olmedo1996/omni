# Chatwoot: SLA (acuerdos de nivel de servicio)

> Referencia de comportamiento para la spec 0034. Chatwoot v4.20.3. La lógica del servidor está en `enterprise/`, que no se lee: lo de abajo sale del esquema de base de datos, de la interfaz (que no es enterprise), de los textos y de la documentación pública. Se cita como `ruta:línea @v4.20.3`.

## 1. Qué es una política

- Una **política** tiene nombre, descripción y hasta tres objetivos en segundos: primera respuesta, siguiente respuesta y resolución, más un interruptor «solo en horario laboral» (`db/schema.rb:1738-1749 @v4.20.3`). La interfaz pide al menos uno y los escribe en minutos u horas (`app/javascript/dashboard/i18n/locale/en/sla.json:52-82 @v4.20.3`).
- El nombre solo admite letras, números, guion y guion bajo (`sla.json:57 @v4.20.3`).
- **No se puede editar**: para cambiar un objetivo hay que borrarla y crear otra ([guía de SLA](https://www.chatwoot.com/hc/user-guide/articles/1713167310-service-level-agreemtns)).
- Solo la crean los administradores, y solo en planes Business y Enterprise (`sla.json:14-27 @v4.20.3`).

## 2. Cómo se aplica

- **Solo con una regla de automatización**: la acción «Add SLA» (`app/javascript/dashboard/routes/dashboard/settings/automation/constants.js:831-832 @v4.20.3`). Al crear una política, la pantalla invita a crear la regla (`sla.json:90-95 @v4.20.3`).
- Una conversación guarda **una** política (`conversations.sla_policy_id`, `db/schema.rb:1056 @v4.20.3`); la aplicación se guarda aparte, única por política y conversación (`applied_slas`, `db/schema.rb:183-195 @v4.20.3`), con estado y fecha de cierre.
- **Una vez aplicada no se puede quitar** ([guía](https://www.chatwoot.com/hc/user-guide/articles/1713167310-service-level-agreemtns)).

## 3. Cómo se mide

Lo que muestra la interfaz (`app/javascript/dashboard/helper/slaHelper.js:72-195 @v4.20.3`), con fechas de vencimiento que calcula el servidor:

- **Primera respuesta**: vence en `sla_frt_due_at`; se mira mientras no haya primera respuesta o si llegó tarde.
- **Siguiente respuesta**: solo cuando ya hubo una primera respuesta y el cliente está esperando (`waiting_since`).
- **Resolución**: mientras la conversación no esté resuelta.
- Al **resolver**, la aplicación se da por terminada (`slaHelper.js:52-56 @v4.20.3`).
- La etiqueta muestra **un solo objetivo**: primero los incumplidos y, entre los demás, el más cercano; texto corto como «FRT 2h 30m» en ámbar, o «FRT missed» en rojo (`slaHelper.js:175-195`, `app/javascript/dashboard/i18n/locale/en/conversation.json:188-194 @v4.20.3`).
- Cada incumplimiento queda como un **evento** (`sla_events`, con tipo y bandeja, `db/schema.rb:1721-1736 @v4.20.3`).

## 4. Avisos

- Tres tipos de notificación: primera respuesta, siguiente respuesta y resolución incumplidas (`app/models/notification.rb:44-46 @v4.20.3`), por correo y push, cada uno activable por la persona (`app/javascript/dashboard/i18n/locale/en/settings.json:158-197 @v4.20.3`).

## 5. Informe

- Informe propio con **tasa de cumplimiento**, **cantidad de incumplimientos** y **conversaciones con SLA**, filtros por política, bandeja, agente, equipo y etiqueta, lista de incumplimientos y CSV (`app/javascript/dashboard/i18n/locale/en/report.json:793-840 @v4.20.3`, [guía del informe](https://chatwoot.com/hc/user-guide/articles/1724145182-how-to-read-sla-reports)).

## 6. Problemas que evitamos

1. **No se puede editar ni quitar**: un error al configurar obliga a borrar la política, y una conversación mal marcada queda así para siempre.
2. **Solo por regla**: un supervisor no puede marcar a mano una conversación urgente.
3. **La tasa de cumplimiento cuenta como cumplidos los SLA que siguen corriendo**, así que un rango reciente se ve mejor de lo que va a ser ([guía del informe](https://chatwoot.com/hc/user-guide/articles/1724145182-how-to-read-sla-reports)).
4. **La lista de incumplimientos no está ordenada** por fecha (misma guía).
5. **No se pausa** cuando la conversación espera al cliente (pendiente o pospuesta): una conversación pospuesta a pedido del cliente puede incumplir la resolución.
6. **El vencimiento se calcula al aplicar**; la documentación no dice qué pasa al reabrir una conversación resuelta.
7. **Solo para planes de pago** y enterprise en instalación propia.

## 7. Qué tomamos

- Los tres objetivos, el horario laboral por política y la aplicación por regla.
- La etiqueta con el objetivo más urgente, ámbar antes de vencer y roja después.
- Un evento por incumplimiento, la notificación y un informe básico.
