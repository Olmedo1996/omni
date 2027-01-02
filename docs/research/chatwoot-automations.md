# Chatwoot: reglas automáticas, bienvenida y fuera de horario (comportamiento)

> Leído en Chatwoot v4.20.3 (solo comportamiento, nada de `enterprise/`, nada de código copiado). Fecha: 2026-12-19. Para la spec [0031](../../specs/0031-automation-rules/spec.md). Complementa [chatwoot-features.md](chatwoot-features.md) (Au1 a Au4, In3, In4) y el diseño de [02 §5](../plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#5-reglas-automáticas-automation).

## 1. Qué es una regla

Una regla de la cuenta (`app/models/automation_rule.rb:1-24 @v4.20.3`) tiene nombre, descripción, **un evento**, una lista de **condiciones** y una lista de **acciones** (las dos en JSON), si está activa y, desde hace poco, una **espera** opcional en minutos (`execution_delay`, de 10 minutos a 30 días, `:28`).

- Solo los administradores las crean y editan (pantalla de Ajustes → Automatización).
- Se pueden **clonar** (`config/routes.rb:179-181`).
- No tienen orden: todas las reglas activas del evento se evalúan, sin «detener después de esta».
- No guardan versiones: editar una regla cambia lo que hará en adelante, sin rastro de cómo era.

## 2. Eventos

El listener (`app/listeners/automation_rule_listener.rb:1-35 @v4.20.3`) escucha cinco eventos:

| Evento | Cuándo |
|---|---|
| `conversation_created` | Se crea una conversación. |
| `conversation_updated` | Cambia cualquier atributo de la conversación (estado, asignado, equipo, prioridad, etiquetas, atributos). |
| `conversation_opened` | La conversación pasa a abierta (también al reabrir). |
| `conversation_resolved` | Se resuelve. |
| `message_created` | Se crea un mensaje (entrante, saliente o nota). |

- `message_created` ignora mensajes de actividad, respuestas automáticas de correo y mensajes creados por una regla (`:18-35`, `:105-108`).
- Los eventos de conversación ignoran los causados por una regla (`:39-41`, `:96-98`) y los de conversaciones que vienen de una respuesta automática de correo (`:42-43`, `:100-103`).
- No hay eventos de tiempo («sin respuesta en X minutos») salvo la espera de §5.

## 3. Condiciones

- Cada condición es `atributo`, `operador`, `valores` y un **conector con la siguiente** (`AND` u `OR`) (`app/services/automation_rules/conditions_filter_service.rb:28-110 @v4.20.3`). Las condiciones se encadenan en una sola línea; no hay paréntesis ni grupos, así que «A y (B o C)» no se puede escribir.
- Se evalúan traduciendo la cadena a una consulta SQL sobre la conversación, el contacto y el mensaje (`:117-170`).
- Atributos (`app/models/automation_rule.rb:55-58`): contenido del mensaje, email, país, estado, tipo de mensaje, idioma del navegador, asignado, equipo, referer, ciudad, empresa, inbox, asunto del correo, teléfono, prioridad, idioma de la conversación, etiquetas, nota privada y atributos personalizados.
- Operadores (`app/javascript/dashboard/routes/dashboard/settings/automation/operators.js @v4.20.3`): igual, distinto, contiene, no contiene, presente, no presente, empieza con y «cambió» (`attribute_changed`, solo en `conversation_updated`, con valor anterior y nuevo, `conditions_filter_service.rb:81-110`).
- Qué atributos ofrece cada evento lo decide la pantalla (`settings/automation/constants.js @v4.20.3`).

## 4. Acciones

Lista cerrada (`app/models/automation_rule.rb:60-65 @v4.20.3`), ejecutadas en orden por `app/services/automation_rules/action_service.rb:9-21`:

- Enviar mensaje al cliente (`:41-46`), enviar adjunto (`:25-34`), agregar nota privada (`:48-53`).
- Agregar o quitar etiqueta, asignar agente o equipo, quitar asignado o equipo, cambiar prioridad, cambiar estado, resolver, abrir, dejar pendiente, posponer, silenciar (`app/services/action_service.rb:9-80`).
- Mandar un correo a un equipo (`action_service.rb:55-64`), la transcripción por correo (`app/services/action_service.rb:82-96`) y un webhook (`action_service.rb:36-39`).

Cómo se ejecutan:
- Cada acción recarga la conversación y se ejecuta sola: si una falla, se registra el error y **las demás siguen** (`action_service.rb:10-18`). No es todo o nada.
- Las acciones quedan hechas «por la regla» (`Current.executed_by`, `:6`), y eso es lo que el listener mira para no volver a dispararse.
- No hay registro de ejecución: la conversación no dice qué regla hizo qué, y la pantalla de reglas no muestra cuándo se ejecutó cada una. Es la queja F8 de [chatwoot-features.md](chatwoot-features.md).
- Un reintento del job puede repetir las acciones (no hay clave por regla y evento).

## 5. Espera (reglas diferidas)

- Con `execution_delay`, el evento no ejecuta: guarda una ejecución pendiente con su hora (`app/models/automation_rule_pending_execution.rb:26-75 @v4.20.3`), única por regla, conversación y «episodio» (el estado y cuándo cambió, o el mensaje).
- Un barrido periódico vuelve a comprobar las condiciones a la hora y ejecuta o descarta (`:28-55`). Editar la regla descarta las pendientes (`automation_rule.rb:49-51`).
- Solo se permite con condiciones que no cambian en la espera (estado e inbox, `:29-31`), y detrás de una opción de la cuenta (`automation_rule_listener.rb:69-80`).
- Sirve para «si sigue pendiente 2 horas, avisar» sin SLA.

## 6. Bienvenida y fuera de horario (no son reglas)

Viven en la bandeja, no en las automatizaciones:

- **Mensaje de bienvenida** (`app/models/inbox.rb:17-18 @v4.20.3`): se manda con el primer mensaje del cliente si nadie le escribió antes y no hubo otra plantilla (`app/services/message_templates/hook_execution_service.rb:37-49`).
- **Horario laboral** por día de la semana, con zona horaria de la bandeja, abierto todo el día o cerrado (`app/models/working_hour.rb:23-60`).
- **Mensaje fuera de horario** (`inbox.rb:21-24`): con cada mensaje entrante fuera de horario, como mucho una vez al día por conversación, y no si un agente escribió en los últimos 5 minutos (`hook_execution_service.rb:24-35`).
- El horario alimenta también el SLA (fuera de este documento).

## 7. Qué le falla y qué cambiamos

| Problema en Chatwoot | Cita | En Omni |
|---|---|---|
| Cadena de AND/OR sin grupos: no se puede escribir «A y (B o C)», y el orden de evaluación confunde. | `conditions_filter_service.rb:28-110` | Grupos «todas» / «alguna» (un nivel), validados con esquema. |
| Una regla no se dispara por eventos de otra regla, pero no hay profundidad ni registro: o se pierde un encadenado útil o no se ve por qué no pasó. | `automation_rule_listener.rb:96-108` | Origen y profundidad en cada evento; una regla nunca se dispara por lo que hizo ella misma; límite de profundidad. |
| Un reintento puede repetir un mensaje automático al cliente. | `action_service.rb:9-21` | Una ejecución por regla y evento (restricción única), y las acciones en la misma transacción. |
| Si una acción falla, las otras siguen: la regla queda a medias. | `action_service.rb:10-18` | Todo o nada por regla, como las macros (0024). |
| Sin orden ni «detener»: dos reglas que asignan pelean y gana la última. | `automation_rule_listener.rb:88-94` | Orden explícito y «no seguir con otras reglas». |
| Nadie sabe por qué pasó algo. | — | Línea en la conversación y registro por regla. |
| Sin forma de probar una regla antes de activarla. | — | Prueba contra conversaciones recientes que muestra qué habría hecho. |
| Editar una regla no deja rastro. | — | Versión por cambio; el registro dice qué versión actuó. |

## Cierre automático (spec 0082)

Chatwoot v4.21.0, sin `enterprise/`.

- **Ajuste por cuenta, no por bandeja** (`app/models/account.rb`, `store_accessor :settings`): `auto_resolve_after`
  en minutos, `auto_resolve_message`, `auto_resolve_ignore_waiting` y `auto_resolve_label`.
- **Cada minuto** (`config/schedule.yml`) un programador recorre las cuentas con el ajuste
  (`Account.with_auto_resolve`, `app/jobs/account/conversations_resolution_scheduler_job.rb`) y encola
  `Conversations::ResolutionJob`.
- **El trabajo** (`app/jobs/conversations/resolution_job.rb`) toma hasta `BULK_ACTIONS_LIMIT` conversaciones
  abiertas con `last_activity_at` anterior al corte (`resolvable_all`); con `ignore_waiting`, solo las que tienen
  `waiting_since IS NULL` (`resolvable_not_waiting`, `app/models/conversation.rb`). Por cada una manda el mensaje,
  pone la etiqueta y llama a `toggle_status`.
- **El mensaje** (`app/services/message_templates/template/auto_resolve.rb`) sale solo dentro de la ventana del
  canal; fuera, deja una actividad «no se envió por la ventana».

| Problema en Chatwoot | En Omni |
|---|---|
| Un solo tiempo para toda la cuenta. | Por bandeja. |
| Por defecto cierra también las que esperan respuesta: un cliente sin contestar ve su conversación cerrada. | Por defecto las deja abiertas; cerrarlas es una opción explícita. |
| Sin orden ni bloqueo: un mensaje que llega durante el lote no impide el cierre. | Lote de las más viejas primero; cada una se comprueba otra vez bajo bloqueo de fila. |
| `toggle_status` no mira atributos obligatorios. | Respeta los atributos obligatorios para resolver (0053). |
| Un reintento puede repetir el mensaje. | Cierre y mensaje en una transacción, con un id de mensaje por período sin actividad. |
