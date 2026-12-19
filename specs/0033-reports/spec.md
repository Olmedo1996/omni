# 0033 · Informes básicos y métricas en vivo

**Estado:** Approved · **Módulo dueño:** `analytics` (nuevo), con un gancho en `conversations` y web · **Fecha:** 2026-12-19

## 1. Problema

Hoy nadie en omni puede responder «¿cuánto tardamos en contestar esta semana?», «¿cuántas conversaciones resolvió Ana?» ni «¿cuántas están sin atender ahora mismo?». Un supervisor solo ve la bandeja y tiene que contar a mano.

Chatwoot tiene informes, pero con fallas conocidas:

- agregados que se suman al escribir y se desfasan si un job se reintenta;
- filas que mezclan fecha de creación y fecha del hecho ([#15445](https://github.com/chatwoot/chatwoot/issues/15445));
- resumen y gráfico que no cuadran ([#6003](https://github.com/chatwoot/chatwoot/issues/6003));
- zona horaria tomada como desfase del navegador ([#15604](https://github.com/chatwoot/chatwoot/issues/15604));
- consultas que compiten con la escritura ([#12874](https://github.com/chatwoot/chatwoot/issues/12874));
- solo los administradores los ven.

Cómo lo hace Chatwoot y qué le falla: [docs/research/chatwoot-reports.md](../../docs/research/chatwoot-reports.md) y [chatwoot-issues.md §4](../../docs/research/chatwoot-issues.md#4-rendimiento-bandeja-consultas-colas-websockets-reportes). Diseño de partida: [JOURNEYS S5](../../docs/JOURNEYS.md) («los reportes leen de modelos de lectura, no bloquean la operación») y [DOMAIN_MODEL](../../docs/DOMAIN_MODEL.md) (analytics: «agregados idempotentes por día y dimensión»).

Backlog: An1 (informe general), An2 (por agente, equipo e inbox), An3 (métricas en vivo), journey S5. Línea 0032 `basic-reports` del índice de [0000](../0000-mvp-scope/spec.md).

## 2. Objetivos / No objetivos

**Objetivos**
- **Resumen en vivo**: abiertas, sin atender, sin asignar, pendientes y pospuestas ahora mismo, con filtro por equipo y bandeja; los mismos números por agente (con su estado de presencia) y por equipo (P7).
- **Informe general** de un rango de fechas:
  - métricas: conversaciones nuevas, resueltas, reabiertas, mensajes recibidos y enviados, primera respuesta, tiempo de resolución y espera del cliente (P3, P4);
  - gráfico por día, semana o mes;
  - comparación con el periodo anterior.
- **Tablas por agente, equipo y bandeja** con las mismas métricas (P5).
- **Filtros**: bandeja, equipo y agente; interruptor «solo horario laboral» (P2).
- **Media y mediana** para los tiempos: una sola conversación de fin de semana no infla el número.
- **Zona de la empresa** (IANA) para cortar los días, también en los cambios de horario (P2).
- **Cada métrica dice con qué fecha cuenta**, en la pantalla y en la API.
- **Exportar a CSV** las tablas y el resumen del rango (P6).
- **Rápido y sin competir con la operación**: se lee de agregados diarios y de una tabla de hechos con índices propios, con tiempo máximo por consulta.

**No objetivos** (cada uno con su sitio)
- Informes por etiqueta, por canal y matriz bandeja × etiqueta (An4): después.
- Mapa de calor por hora y distribución de la primera respuesta (An5): después.
- CSAT (An6), informe de SLA (An7, con la spec de SLA) y métricas de bots (An8, con IA).
- Desglose al pulsar un punto del gráfico: después; las tablas ya llevan a la lista de conversaciones filtrada.
- Informes programados por correo: después.
- Motor analítico externo (ClickHouse, réplica de lectura): solo si se mide la necesidad ([03](../../docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md)).

## 3. Actores, tenant y permisos

- **Administrador**: ve todo: todas las bandejas, equipos y agentes.
- **Supervisor**: ve todo, como hoy en la bandeja (P1).
- **Agente**: ve solo «Mis métricas», un resumen con sus propios números del rango, sin los de los demás (P1).
- **Permiso nuevo**: `reports.read` (administrador y supervisor). «Mis métricas» solo pide sesión en la empresa.
- Todo es de una empresa: `tenant_id` sale de la sesión, con RLS en las tablas nuevas. Ningún informe muestra datos de otra empresa.
- Los agentes que ya no están en la empresa salen en las tablas con su nombre y la marca «ya no está», para que los totales cuadren.

## 4. Flujos

### Principal: revisar la semana

1. El supervisor abre «Informes». Ve primero el resumen en vivo: 12 abiertas, 3 sin atender, 2 sin asignar.
2. Debajo está el informe general de los últimos 7 días (por defecto), con tarjetas que comparan con los 7 días anteriores: «Primera respuesta: mediana 4 min, media 11 min, −20 %».
3. Cambia a «Últimos 30 días» y agrupa por semana; filtra por la bandeja «Ventas».
4. Abre la pestaña «Agentes» y ordena por resueltas. Pulsa una fila y llega a la lista de conversaciones de ese agente.
5. Descarga el CSV de la tabla.

### Agente: sus números

1. Ana abre «Mis métricas» desde su menú. Ve sus conversaciones resueltas, su primera respuesta y su espera media de la semana, sin datos de otros.

### Alternativos y de fallo

- **Rango sin datos**: tarjetas en 0 y «—» en los tiempos, con el texto «Sin datos en este rango», nunca un error.
- **Consulta lenta**: si se agota el tiempo máximo, la tarjeta o la tabla muestra un error con «Reintentar»; las demás se ven igual.
- **Rango no válido** (más de 366 días, «hasta» antes de «desde», fecha futura): 422 con el campo.
- **Sin permiso**: un agente que pide `/reports/summary` recibe 403; en la web no ve la entrada «Informes», solo «Mis métricas».
- **Agregados atrasados**: hoy se actualiza en menos de un minuto; la pantalla dice «actualizado hace 40 s».

## 5. Reglas de negocio e invariantes

### 5.1 Ciclos y hechos

Un **ciclo** de una conversación empieza al crearse o al reabrirse, y termina al resolverse. Los hechos se registran una sola vez, en la misma transacción que el cambio:

| Hecho | Cuándo | Valor | Agente |
|---|---|---|---|
| `conversation_created` | se crea la conversación | — | — |
| `conversation_reopened` | se reabre | segundos desde la última resolución | asignado al reabrir |
| `first_response` | primera respuesta humana del ciclo | segundos desde el inicio del ciclo | quien respondió |
| `reply` | respuesta humana con el cliente esperando | segundos desde el primer mensaje sin responder del cliente | quien respondió |
| `conversation_resolved` | se resuelve | segundos desde el inicio del ciclo | asignado al resolver |

- **Respuesta humana**: mensaje saliente (no nota) de una persona (`sender_type = user`). No cuentan las reglas automáticas, los saludos y fuera de horario, los mensajes del sistema ni los ecos del proveedor (P3).
- **Cliente esperando**: desde su primer mensaje sin respuesta humana. Un segundo mensaje del cliente no reinicia el reloj; una nota interna no lo para (P4).
- Cada hecho guarda la **bandeja, el equipo y el agente del momento**. Si la conversación cambia de equipo después, el hecho no cambia.
- `conversations.first_reply_at` pasa a marcarse solo con respuestas humanas, igual que la primera respuesta del informe (hoy cuenta cualquier saliente).

### 5.2 Métricas y con qué fecha cuentan

| Métrica | Fecha que cuenta | Cálculo |
|---|---|---|
| Conversaciones nuevas | creación | número de `conversation_created` |
| Resueltas | resolución | número de `conversation_resolved` |
| Reabiertas | reapertura | número de `conversation_reopened` |
| Mensajes recibidos / enviados | creación del mensaje | mensajes `incoming` / salientes humanos (sin notas) |
| Primera respuesta | respuesta | media y mediana de `first_response` |
| Tiempo de resolución | resolución | media y mediana de `conversation_resolved` |
| Espera del cliente | respuesta | media y mediana de `reply` |

- En las tablas por **agente**, cada métrica usa el agente del hecho; los mensajes enviados, quien los envió; las conversaciones nuevas no se reparten por agente (aparecen en el total).
- Por **equipo** y **bandeja**, la del momento del hecho.
- La pantalla y la API dicen al lado de cada métrica con qué fecha cuenta (fixes #15445).

### 5.3 Horario laboral

- Cada hecho guarda también el valor **en horario laboral**: los segundos que caen dentro del horario de la bandeja (spec 0031), en su zona. Una bandeja «siempre abierta» o sin horario da el mismo valor (P2).
- Si el horario de la bandeja cambia, los hechos pasados conservan su valor; la pantalla lo dice en la ayuda del interruptor.

### 5.4 Días, zona y rangos

- Los días se cortan con la **zona IANA de la empresa** (`tenants.time_zone`), con sus cambios de horario.
- Si la empresa cambia de zona, los agregados se recalculan desde los hechos con la nueva zona.
- **Rangos** de días completos, de 1 a 366 días; hoy incluido.
- **Agrupación**: día (rangos de hasta 92 días), semana (lunes a domingo, de 14 a 366 días) o mes (de 60 a 366 días).
- **Periodo anterior**: los mismos días justo antes.

### 5.5 En vivo

| Número | Definición |
|---|---|
| Abiertas | `status = open` |
| Sin atender | abiertas sin respuesta humana en el ciclo o con el cliente esperando |
| Sin asignar | abiertas sin agente |
| Pendientes | `status = pending` |
| Pospuestas | `status = snoozed` |

- Por agente: abiertas asignadas, sin atender asignadas y su estado (en línea, ocupado, desconectado; spec 0027).
- Por equipo: abiertas, sin atender y sin asignar.
- Se refresca cada 30 s mientras la pestaña está visible (P7).

### 5.6 Mediana

- La mediana se calcula sobre los hechos del rango con `percentile_cont`, con el mismo tiempo máximo. La media sale de los agregados.

## 6. Concurrencia e idempotencia

- **Hechos**: se insertan en la transacción del cambio, con clave única `(tenant_id, kind, source_id)`, donde `source_id` es el evento de la conversación o el mensaje. `ON CONFLICT DO NOTHING`: un reintento no duplica.
- **Agregados**: el job `analytics.rollup` recibe `(tenant, día)` y **recalcula** ese día entero desde los hechos y los mensajes. Primero bloquea la fila `report_days (tenant, día) FOR UPDATE`, luego borra e inserta. Dos jobs del mismo día se ordenan y dan lo mismo.
- **Cuándo se encola el job**: con `InsertTx` en la transacción del hecho, único por `(tenant, día)` mientras está pendiente, con 30 s de espera para juntar los hechos de una ráfaga.
- **Cambio de zona** de la empresa: encola un job `analytics.rebuild` que recalcula todos los días con hechos, por tandas.
- **Ciclos**: el inicio del ciclo y la espera del cliente viven en la fila de la conversación, que ya se bloquea al escribir (versión, ADR-0022).

## 7. Contratos

### API (OpenAPI, tag `reports`)

Todas aceptan `from`, `to` (fechas `YYYY-MM-DD` en la zona de la empresa) e `inbox_id`, `team_id`, `agent_id` y `business_hours` opcionales.

| Método y ruta | Devuelve | Permiso |
|---|---|---|
| `GET /api/v1/reports/live` | números en vivo (`team_id`, `inbox_id` opcionales) | `reports.read` |
| `GET /api/v1/reports/live/agents` | en vivo por agente | `reports.read` |
| `GET /api/v1/reports/live/teams` | en vivo por equipo | `reports.read` |
| `GET /api/v1/reports/summary` | tarjetas del rango y del anterior, con `counted_by` por métrica | `reports.read` |
| `GET /api/v1/reports/timeseries?metric=&group_by=` | serie de una métrica | `reports.read` |
| `GET /api/v1/reports/agents` · `/teams` · `/inboxes` | filas por dimensión | `reports.read` |
| `GET /api/v1/reports/me` | resumen del agente que pregunta | sesión |

- **CSV**: `Accept: text/csv` en `summary`, `agents`, `teams` e `inboxes`, con la zona y el rango en la primera línea y celdas protegidas contra fórmulas (`=`, `+`, `-`, `@` al inicio).
- **Errores**:
  - 422 `invalid_range` o `invalid_filter` con el campo;
  - 403 sin permiso;
  - 503 `report_timeout` si se agota el tiempo máximo;
  - 429 si se pasa el límite de 60 consultas por minuto y persona (política `reports`).

### Eventos

- Ninguno nuevo hacia fuera. Los hechos se escriben por un puerto que `conversations` llama dentro de su transacción (`UseReporter`, como `UseAutomator`).

## 8. Datos

### Migración

- `report_events` (hechos):
  - columnas: `tenant_id`, `id`, `kind`, `source_id`, `conversation_id`, `inbox_id`, `team_id`, `agent_id`, `occurred_at`, `seconds`, `business_seconds`;
  - único `(tenant_id, kind, source_id)`;
  - índices `(tenant_id, kind, occurred_at)` y `(tenant_id, agent_id, kind, occurred_at)`.
- `report_daily` (agregados):
  - columnas: `tenant_id`, `day`, `dimension` (`all`, `agent`, `team`, `inbox`), `dimension_id`, `metric`, `count`, `sum_seconds`, `sum_business_seconds`;
  - clave `(tenant_id, day, dimension, dimension_id, metric)`.
- `report_days`: `(tenant_id, day)` con `computed_at`, para bloquear el recálculo y decir «actualizado hace…».
- En `conversations`:
  - `cycle_started_at` (creación o última reapertura);
  - `cycle_replied_at` (primera respuesta humana del ciclo);
  - `awaiting_reply_since` (primer mensaje del cliente sin respuesta).
- Índice `messages (tenant_id, created_at)` para contar mensajes por día.
- RLS en las tres tablas nuevas. Se borran con la empresa. No guardan texto ni datos del contacto.
- **Relleno**: un job único reconstruye los hechos de las conversaciones existentes desde sus eventos y mensajes, así que los informes no empiezan vacíos (P8).

### Referencia Chatwoot y mejoras

| Concepto | Chatwoot @v4.20.3 | omni | Por qué cambia |
|---|---|---|---|
| Hechos | `reporting_events`, escritos por un oyente en un job | `report_events` en la transacción del cambio, con clave única | Un reintento no duplica |
| Agregados | `reporting_events_rollups`, sumados al escribir | `report_daily`, recalculado por empresa y día | Un reintento no desfasa (su propio código lo admite) |
| Zona | desfase del navegador; agregados solo con `reporting_timezone` | zona IANA de la empresa, siempre | Cambios de horario y números iguales para todos |
| Dimensión del hecho | asignado actual | bandeja, equipo y agente del momento | El informe no cambia si se reasigna después |
| Primera respuesta | una por conversación; reapertura reinicia por evento | una por ciclo, con inicio en la fila | Definición documentada (#6418) |
| Permisos | solo administradores | administrador y supervisor; agente ve lo suyo | El supervisor necesita su equipo |
| Tiempos | media | media y mediana | La media engaña con valores extremos |

## 9. UX

- **Entrada «Informes»** en el menú, solo con `reports.read`; «Mis métricas» en el menú de la persona.
- **Pantalla** con pestañas Resumen, Agentes, Equipos y Bandejas. La ruta se carga aparte, así que no suma a la carga inicial (presupuesto 250 KB).
- **Arriba**: rango (7 y 30 días, 3 y 12 meses, a medida), agrupación, filtros e interruptor de horario laboral, todo guardado en la URL.
- **Resumen**:
  - fila de números en vivo;
  - tarjetas del rango con el cambio frente al periodo anterior; una flecha verde o roja según si mejora (menos tiempo es mejor);
  - un gráfico de barras por métrica.
- **Gráficos en SVG propio**, sin librería nueva, con los colores del sistema de diseño y modo oscuro.
- **Tablas** ordenables; cada fila lleva a la lista de conversaciones filtrada.
- **Cada tarjeta** lleva una ayuda con la definición y la fecha con que cuenta.
- **Estados**: cargando con esqueletos, vacío con «Sin datos en este rango», error por tarjeta con «Reintentar».
- **Diseño como libredesk**: tarjetas sobrias, números grandes y tablas densas.

## 10. Observabilidad y auditoría

- Métricas:
  - `omni.reports.query.duration` por endpoint;
  - `omni.reports.rollup.duration`;
  - `omni.reports.rollup.lag`: segundos entre el último hecho y el último recálculo.
- Logs sin datos de contactos ni texto, solo ids y duración.
- Sin auditoría: es solo lectura.

## 11. Tests

- **Unitarios**: horario laboral con cambio de horario y días cerrados; agrupación por semana y mes en la zona; periodo anterior; protección de celdas CSV.
- **Integración**: un escenario sembrado (crear, responder, reabrir, resolver, con regla automática y nota) da exactamente los números esperados en `summary`, `agents`, `live` y `me`. Los saludos automáticos no cuentan como primera respuesta.
- **Concurrencia**: dos recálculos del mismo día a la vez dan el mismo resultado; un hecho repetido no se duplica.
- **Plan**: con datos sembrados, `summary` usa `report_daily` y la mediana usa el índice de `report_events`.
- **Aislamiento**: operaciones `reports.*` y jobs `analytics.rollup` y `analytics.rebuild` declarados en la suite; ningún informe ve la marca de la otra empresa.
- **E2E**: un administrador resuelve una conversación y la ve en el informe; un agente ve «Mis métricas» y no ve «Informes».

## 12. Criterios de aceptación

- [ ] Dado un rango con 3 conversaciones resueltas, el resumen, el gráfico y la tabla dan 3 (sin desfases entre ellos).
- [ ] Una conversación reabierta y resuelta dos veces cuenta 2 resueltas, 1 reabierta y 2 primeras respuestas si se respondió en cada ciclo.
- [ ] Un saludo automático no cuenta como primera respuesta ni marca `first_reply_at`.
- [ ] Con zona `America/Argentina/Buenos_Aires`, una resolución a las 22:30 del lunes cuenta el lunes, no el martes.
- [ ] Un job de recálculo reintentado no cambia los números.
- [ ] Cambiar la zona de la empresa recalcula los días.
- [ ] Un supervisor ve los informes; un agente recibe 403 en `/reports/summary` y ve sus números en `/reports/me`.
- [ ] El CSV abre en una hoja de cálculo y una celda que empieza con `=` no se ejecuta.
- [ ] Una consulta que se agota da 503 visible en su tarjeta, nunca un 0 falso.
- [ ] La carga inicial del panel sigue en 250 KB o menos.

## 13. Rollout

- Sin feature flag: la entrada aparece con el permiso.
- La migración añade tablas y columnas; el relleno corre una vez como job y se puede repetir sin duplicar.
- Compatible con la API actual: `first_reply_at` cambia de significado solo para salientes automáticos (se documenta en el changelog de la API).

## 14. Clarificaciones

- P: ¿Las 8 recomendaciones de §15? → R: «Apruebo las 8» (Diego, 2026-12-19). Se implementan tal como están escritas.

## 15. Preguntas abiertas

Cada una con mi recomendación:

1. **P1 · Quién ve los informes.** Chatwoot: solo administradores. → Recomiendo administrador y supervisor con todo, y el agente solo «Mis métricas».
2. **P2 · Zona y horario laboral.** → Recomiendo la zona IANA de la empresa para cortar los días y el interruptor «solo horario laboral» con el horario de cada bandeja (spec 0031), guardado al escribir el hecho.
3. **P3 · Qué cuenta como primera respuesta.** → Recomiendo la primera respuesta humana de cada ciclo (crear o reabrir), sin reglas, saludos ni notas, y que `first_reply_at` use la misma definición.
4. **P4 · Espera del cliente.** → Recomiendo incluirla: desde el primer mensaje sin responder del cliente hasta la respuesta humana, con media y mediana.
5. **P5 · Dimensiones del MVP.** → Recomiendo general, agente, equipo y bandeja; etiquetas, canal y mapa de calor después.
6. **P6 · CSV.** En el backlog estaba para después (An9). → Recomiendo incluirlo ya en las tablas y el resumen: es barato y se pide siempre.
7. **P7 · Cómo se refresca lo en vivo.** → Recomiendo consultar cada 30 s mientras la pestaña está visible, como Chatwoot, sin tiempo real.
8. **P8 · Datos existentes.** → Recomiendo un relleno único desde los eventos y mensajes ya guardados, para que los informes no empiecen vacíos al probar.

## 16. Notas de implementación

Decisiones tomadas al implementar, que cambian o precisan la spec:

- **Hechos por triggers, no por `UseReporter`.** Los hechos de `report_events` los escriben triggers de PostgreSQL sobre `conversation_events` (creada, reabierta, resuelta) y `messages` (`kind = 'message'`), en la misma transacción y con `ON CONFLICT DO NOTHING`. Así ningún camino de escritura (bandeja, reglas, acciones masivas, canales) se olvida de llamar al puerto, y el relleno inicial es el mismo código.
- **Segundos laborables al agregar.** `business_seconds` se calcula en el job `analytics.rollup` (cada 30 s), no al escribir el hecho, con el horario de la bandeja que expone `automations` (`WorkingTime`). Cambiar un horario no reescribe lo ya calculado, como dice la pista de la pantalla.
- **Empresas desde `tenants`.** El job global lista las empresas desde la tabla `tenants` y trabaja cada una dentro de `WithTenant`: sin empresa, RLS no deja ver ninguna fila de `report_events` con el rol `omni_app`.
- **Dos o más filtros leen los hechos.** `report_daily` guarda totales generales y por una dimensión; con dos filtros a la vez el resumen y la serie se calculan sobre `report_events` (más lento, dentro del mismo tiempo máximo de 5 s). Las medianas siempre se calculan sobre los hechos con `percentile_cont`.
- **CSV en el navegador.** En lugar de `Accept: text/csv`, la pantalla arma el CSV con lo que ya mostró (tablas y serie), con las mismas protecciones contra fórmulas. Los tiempos van en segundos y el rango va en el nombre del archivo (`omni-agents-<desde>-<hasta>.csv`). Ahorra una segunda consulta y no cuenta para el límite.
- **Ruta de la serie.** Es `GET /api/v1/reports/series` (no `/timeseries`), con `metric` y `group_by`.
- **Dimensión de un mensaje.** Un hecho guarda la bandeja, el equipo y el agente que tenía la conversación al escribirse; si después cambia de equipo, lo ya contado no se mueve. En el relleno inicial no hay historia de equipos, así que los mensajes antiguos cuentan para el equipo actual de su conversación.
- **Presencia.** Los agentes salen «en línea» u «ocupado» si mandaron latido en los últimos 90 s; si no, «desconectado».
- **Guía de prueba local:** `docs/guides/reports/README.md`.
