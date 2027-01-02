# 0076 · El informe del tono del cliente

**Estado:** Approved · **Módulo dueño:** analytics · **Fecha:** 2027-01-02

## 1. Problema
Desde la spec 0058 la IA lee el tono del cliente en cada conversación y puede subir la prioridad,
pero nada muestra cuántos clientes llegan molestos o con urgencia, ni si se los atiende antes. Un
supervisor no puede saber si la lectura del tono le sirve. Es la segunda parte del tono que Diego
pidió terminar (2027-01-02), después de las reglas por tono (0075). La
[investigación](../../docs/research/customer-tone-chatwoot-libredesk.md) resume qué hace Chatwoot.

## 2. Objetivos / No objetivos
**Objetivos**
1. Una pestaña **Tono** en **Informes**, con los filtros de bandeja y equipo.
2. Para las conversaciones creadas en el rango: cuántas leyó la IA, cuántas piden atención (último
   tono urgente o negativo) y cuántas veces la IA subió la prioridad por el tono.
3. Una tabla por último tono leído (urgente, negativo, neutral, positivo, sin leer) con
   conversaciones, resueltas y la primera respuesta media.

**No objetivos**
- Gráfico del tono por día y comparación con el periodo anterior: después, si hace falta.
- El tono de cada mensaje: se guarda solo el último de la conversación.
- Filtro por agente: el tono es del cliente, no de quien atiende.

## 3. Actores, tenant y permisos
Quien lee informes (`reports.read`), como el resto de las pestañas. El tenant sale de la sesión;
las consultas corren dentro de la transacción con RLS.

## 4. Flujos
1. El supervisor abre **Informes → Tono** en los últimos 30 días.
2. Ve 120 conversaciones, 90 leídas, 14 que piden atención y 9 prioridades subidas.
3. En la tabla ve que las urgentes tuvieron primera respuesta en 4 min y las neutrales en 25 min.

## 5. Reglas
- **Conversaciones:** las creadas en el rango, en la zona horaria de la empresa.
- **Grupo:** el último tono leído. Con urgencia va a **Urgente**, sea cual sea el tono; sin lectura,
  a **Sin leer**. La tabla siempre trae los cinco grupos en ese orden.
- **Resueltas:** las del grupo que hoy están resueltas.
- **Primera respuesta media:** entre la creación y la primera respuesta de una persona, solo de las
  respondidas; sin respondidas, «—».
- **Prioridades subidas:** los eventos `tone_priority_raised` del rango, de conversaciones de la
  bandeja o el equipo filtrados.

## 6. Concurrencia e idempotencia
Solo lectura. Dos consultas; el informe no guarda nada.

## 7. Contratos
`GET /api/v1/reports/tone?from&to&team_id&inbox_id` → `ReportTone`: `range`, `time_zone`,
`conversations`, `groups[]` (`tone`, `conversations`, `resolved`, `reply_seconds` o `null`) y
`priority_raises`. Un rango inválido responde 422, como las demás pestañas.

## 8. Datos
Sin tablas nuevas: usa `conversations` (`tone`, `tone_urgent`, `first_reply_at`) y
`conversation_events`.

## 9. UX
- Pestaña **Tono** después de **Asistente de IA**; oculta el filtro de agente y el de horario
  laboral.
- Cuatro cifras arriba (conversaciones, leídas por la IA, piden atención, prioridades subidas) y la
  tabla por tono. Sin conversaciones en el rango, un aviso.

## 10. Observabilidad y auditoría
La consulta usa el mismo límite de tiempo y las mismas métricas que los demás informes. No se
audita.

## 11. Tests
- Unidad: el reparto en grupos (urgencia gana, «none» es sin leer, la media se pondera).
- Integración: tras leer el tono dos veces, el informe cuenta la conversación como positiva y dos
  prioridades subidas; otra empresa ve cero.
- Aislamiento: la ruta entra en la prueba de fugas entre empresas.
- Panel: la pestaña muestra las cifras y la tabla, sin filtro de agente.

## 12. Criterios de aceptación
- [ ] Dado un rango con conversaciones leídas, veo cuántas piden atención y cuánto tardamos con ellas.
- [ ] Dado un rango vacío, veo el aviso.
- [ ] Dada otra empresa, sus números no se ven.

## 13. Rollout
Directo, sin ajuste.

## 14. Clarificaciones
- P: ¿Agrupar por el tono de cada lectura o por el último? → R: por el último: es el que se guarda y
  el que ven en la lista; contar lecturas inflaría las conversaciones largas.
- P: ¿Urgente es un tono más? → R: no en los datos, pero sí en el informe: es lo que más importa
  atender rápido.
- P: ¿Filtro por agente? → R: no; el tono es del cliente.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- Consultas `ToneByConversation` y `TonePriorityRaises` en `db/queries/analytics/reports.sql`; el
  reparto en grupos vive en `analytics/app/tone.go`.
- Para probar: [guía de IA](../../docs/guides/ai/README.md), Paso 10, punto 9.
