# Informes en Chatwoot

> Fecha: 2026-12-19 · Versión de referencia: Chatwoot `v4.20.3` (copia local de solo lectura; no se ha leído `enterprise/`). Solo comportamiento: no se copia código. Cada hecho lleva `ruta:línea @v4.20.3`.

## 1. Qué hace

### De dónde salen los números

- **Una tabla de hechos**, `reporting_events`: cada fila es un hecho con nombre, valor en segundos, valor en horario laboral, inicio y fin, y la cuenta, bandeja, agente y conversación (`app/models/reporting_event.rb:3-17`).
- **Un oyente escribe los hechos** cuando pasa algo (`app/listeners/reporting_event_listener.rb`):
  - `conversation_resolved`: segundos desde que se creó la conversación hasta que se resolvió, con el agente asignado en ese momento (`:4-25`).
  - `first_response`: segundos desde la última «actividad no humana» (creación, reapertura o traspaso desde un bot) hasta el primer mensaje humano, con quien respondió (`:27-47`, `app/helpers/reporting_event_helper.rb:20-40`).
  - `reply_time`: cada vez que el cliente espera y un agente responde, segundos desde `waiting_since` hasta la respuesta, con el agente asignado (`:49-72`).
  - `conversation_opened`: al reabrir, segundos desde la última resolución (`:101-124`).
  - `conversation_bot_handoff` y `conversation_bot_resolved`, para los bots (`:74-99`, `:139-149`).
- **Qué cuenta como respuesta humana**: un mensaje saliente de una persona, sin regla automática ni campaña, ni nota privada, ni reenvío (`app/models/message.rb:417-428`). La primera respuesta se marca una sola vez por conversación (`app/models/message.rb:279-290,436-444`).
- **Horario laboral**: el valor en horario laboral se calcula al escribir el hecho con el horario y la zona de la bandeja; sin horario activo vale 0 (`app/helpers/reporting_event_helper.rb:2-18`).
- **Agregados diarios** en `reporting_events_rollups`: por cuenta, día, dimensión (cuenta, agente, bandeja, equipo) y métrica, con cuenta y sumas (`app/models/reporting_events_rollup.rb:3-21,28`). Se actualizan sumando al escribir cada hecho, con `upsert` y `count = count + EXCLUDED.count` (`app/services/reporting_events/rollup_service.rb:53-80`). Solo se llenan si la cuenta tiene `reporting_timezone` (`rollup_service.rb:25-27`).

### Qué muestra

- **Pantallas** (`app/javascript/dashboard/routes/dashboard/settings/reports/reports.routes.js:43-172`): Resumen (en vivo), Conversaciones, Agentes, Bandejas, Equipos, Etiquetas, CSAT, Bots y SLA (este último de pago).
- **Resumen en vivo**: abiertas, sin atender, sin asignar y pendientes, con filtro por equipo (`app/controllers/api/v2/accounts/live_reports_controller.rb:7-14`), más los mismos números por agente o por equipo (`:16-31`), mapas de calor por hora y estado de los agentes (`LiveReports.vue`). «Sin atender» es abierta sin primera respuesta o con el cliente esperando (`app/models/conversation.rb:101`). Se refresca sola cada cierto tiempo (`StatsLiveReportsContainer.vue`, `useLiveRefresh`).
- **Informe de conversaciones**: tarjetas con conversaciones, mensajes recibidos y enviados, primera respuesta media, resolución media, resueltas y tiempo de espera del cliente (`app/builders/v2/report_builder.rb:39-49`), con gráfico por día, semana, mes o año (`constants.js:1-29`).
- **Rangos**: últimos 7 y 30 días, 3 y 6 meses, último año y uno a medida; cada rango permite ciertas agrupaciones (`constants.js:31-77`).
- **Comparación con el periodo anterior** de la misma duración (`app/controllers/api/v2/accounts/reports_controller.rb:167-178`).
- **Interruptor «horario laboral»** en los filtros (`ReportFilters.vue:371`).
- **Tablas por agente, bandeja y equipo**: conversaciones, resueltas, primera respuesta, resolución y espera media (`app/builders/v2/reports/agent_summary_builder.rb:20-30`).
- **Descarga CSV** de cada tabla y del tráfico por hora (`reports_controller.rb:40-51,99-103`, `app/views/api/v2/accounts/reports/*.csv.erb`).
- **Desglose**: al pulsar un punto del gráfico, la lista de conversaciones o mensajes de ese tramo, paginada (`app/builders/v2/reports/drilldown_builder.rb:1-60`).

### Permisos y zona horaria

- **Solo administradores** ven los informes (`app/policies/report_policy.rb:2-4`).
- **La zona sale del navegador** como desfase numérico (`timezone_offset`), no como zona IANA (`app/builders/v2/report_builder.rb:14-15`).

## 2. Qué le falla

- **Sumas que pueden duplicarse**: el agregado suma al escribir; si el job se reintenta, el hecho crudo se puede escribir dos veces y el agregado queda desfasado. Su propio código lo admite: «puede infrarreportar temporalmente; el agregado se puede reconstruir» (`reporting_event_listener.rb:154-163`).
- **Dos bases de tiempo en la misma fila**: las conversaciones se cuentan por fecha de creación y las resoluciones y tiempos por fecha del hecho, así que un día puede mostrar una resolución sin su conversación ([#15445](https://github.com/chatwoot/chatwoot/issues/15445)).
- **Resumen y gráfico que no cuadran**: una petición manda la zona y la otra no, y los números del mismo día difieren ([#6003](https://github.com/chatwoot/chatwoot/issues/6003)).
- **Zona por desfase, no por zona**: un desfase fijo se equivoca en los días de cambio de horario. Los filtros de fecha de conversaciones comparan días en UTC ([#15604](https://github.com/chatwoot/chatwoot/issues/15604)).
- **Lento con volumen**: con más de 50 agentes, un informe tarda 32 s y compite con la escritura ([#12874](https://github.com/chatwoot/chatwoot/issues/12874)).
- **Primera respuesta dudosa**: se reporta una media de 3 h cuando se respondió antes, sin causa publicada ([#6418](https://github.com/chatwoot/chatwoot/issues/6418)).
- **El agente asignado al resolver se lleva el mérito** de la resolución y del tiempo de espera, aunque respondiera otro (`reporting_event_listener.rb:16,62`).
- **Solo administradores**: un supervisor no ve los informes de su equipo, y un agente no ve los suyos.

Las issues completas están en [chatwoot-issues.md §4](chatwoot-issues.md).

## 3. Qué toma omni y qué cambia

- **Toma**:
  - una tabla de hechos con valor y valor en horario laboral;
  - las mismas métricas de base: conversaciones, mensajes, primera respuesta, resolución, espera del cliente y reaperturas;
  - el resumen en vivo con «sin atender»;
  - las tablas por agente, bandeja y equipo;
  - rangos con agrupación, comparación con el periodo anterior, interruptor de horario laboral y CSV.
- **Cambia**:
  - Los hechos se escriben en la misma transacción que el cambio, con clave única, así que nunca se duplican.
  - Los agregados diarios se **recalculan** por empresa y día desde los hechos, en lugar de sumarse, así que un reintento no los desfasa.
  - La zona es la IANA de la empresa, así que los días de cambio de horario cuadran.
  - Cada métrica dice con qué fecha cuenta.
  - Se guardan la bandeja, el equipo y el agente del momento del hecho, así que el informe no cambia si la conversación cambia de equipo después.
  - Supervisores y, opcionalmente, agentes ven informes.
  - Hay mediana además de media.
- Detalle en la spec 0033.
