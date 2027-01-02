# 0073 · El informe del embudo de ventas

**Estado:** Approved · **Módulo dueño:** deals · **Fecha:** 2027-01-02

## 1. Problema
El tablero del embudo (spec 0060) muestra lo que hay hoy en cada etapa, pero no responde lo que un
dueño pregunta cada mes: de lo que entró, ¿cuánto llegó a propuesta?, ¿cuánto ganamos?, ¿por qué
perdemos?, ¿quién vende más? El historial del embudo ya guarda cada cambio de etapa, así que los
datos están. Era el siguiente punto del roadmap que Diego pidió seguir (2027-01-02). La
[investigación](../../docs/research/chatwoot-pipeline-report.md) resume qué hace Chatwoot (no tiene
embudo) y qué tomamos de sus informes.

## 2. Objetivos / No objetivos
**Objetivos**
1. Un botón **Informe** en el tablero abre el informe del embudo elegido.
2. Períodos: últimos 7, 30 y 90 días, y el último año.
3. Tarjetas: creadas, ganadas (cantidad y valor), perdidas (cantidad y valor), tasa de cierre y días
   promedio hasta ganar.
4. Embudo: de las creadas en el período, cuántas llegaron a cada etapa abierta o más lejos, y lo
   que cada etapa tiene abierto hoy.
5. Los 5 motivos de pérdida más comunes y una tabla por responsable.

**No objetivos**
- Rango de fechas a medida, comparación con el período anterior y exportar a CSV: después.
- Tiempo promedio en cada etapa: necesita más historial; queda para una segunda versión.
- Informe de varios embudos juntos.

## 3. Actores, tenant y permisos
Quien lee oportunidades (`deals.read`). El tenant sale de la sesión; las consultas corren dentro de
la transacción con RLS.

## 4. Flujos
1. El dueño abre **Embudo** y toca **Informe**.
2. Ve los últimos 30 días; cambia a **Último año**.
3. Ve que de 40 creadas, 18 llegaron a Propuesta y 9 se ganaron; «El precio» es el motivo más común.

## 5. Reglas
- **Creadas:** oportunidades del embudo creadas en el período (incluye las borradas, no las que se
  movieron a otro embudo).
- **Llegó a una etapa:** una oportunidad creada en el período llegó a una etapa abierta si hoy está
  en ella o más adelante, si alguna vez pasó por ella o más adelante según el historial, o si se
  ganó. Volver atrás no le quita lo alcanzado.
- **Ganadas y perdidas:** las cerradas en el período, se hayan creado cuando sea.
- **Tasa de cierre:** ganadas sobre ganadas más perdidas del período, redondeada; sin cerradas no
  hay tasa.
- **Días hasta ganar:** promedio entre creación y cierre de las ganadas del período.
- **Abiertas hoy:** lo que cada etapa tiene abierto ahora, sin importar el período.
- **Por responsable:** ganadas en el período y abiertas hoy; hasta 50 filas.

## 6. Concurrencia e idempotencia
Solo lectura. Cada parte es una consulta; el informe no guarda nada.

## 7. Contratos
`GET /api/v1/pipelines/{id}/report?days=7|30|90|365` (por defecto 30) → `PipelineReport`:
`created`, `won`, `won_amount_cents`, `lost`, `lost_amount_cents`, `won_days`, `win_rate` (o
`null`), `stages[]` (`stage_id`, `name`, `reached`, `open_count`, `open_amount_cents`),
`lost_reasons[]` (`reason`, `count`) y `owners[]` (`owner_id` o `null`, `won`, `won_amount_cents`,
`open`, `open_amount_cents`). Otro `days` responde 422; un embudo de otra empresa, 404.

## 8. Datos
Sin tablas nuevas: usa `deals` y `deal_events` con sus índices por tenant y embudo.

## 9. UX
- Botón **Informe** con ícono de gráfico en la barra del tablero.
- Página `/pipeline/report` y `/pipeline/$pipelineId/report`, con el selector de embudo, el de
  período y **Volver al tablero**.
- Cuatro tarjetas; barras del embudo con el porcentaje de las creadas; motivos con su barra; tabla
  por responsable. Sin datos en el período: un aviso que sugiere un período más largo.

## 10. Observabilidad y auditoría
La ruta queda en las métricas HTTP como cualquier otra. No es una acción que se audite.

## 11. Tests
- Integración: cinco oportunidades (una vuelve atrás, una ganada, una perdida con motivo, una creada
  hace 100 días y ganada hoy): cuentas del embudo, totales, tasa, motivos, responsable, el año
  cuenta la vieja como creada y `days=12` responde 422.
- Aislamiento: la ruta entra en la prueba de fugas entre empresas.
- Panel: el informe se abre desde el tablero y muestra todo; un período vacío lo dice.

## 12. Criterios de aceptación
- [ ] Dado un embudo con ventas, cuando abro **Informe**, veo cuántas llegaron a cada etapa.
- [ ] Dado un período sin nada, veo el aviso y no ceros sueltos.
- [ ] Dada otra empresa, su informe no se puede leer.

## 13. Rollout
Directo, sin ajuste.

## 14. Clarificaciones
- P: ¿«Llegó» cuenta solo la etapa actual o todo lo que recorrió? → R: todo lo que recorrió, con el
  historial; si no, una oportunidad que volvió a Nuevo desaparecería del embudo.
- P: ¿Las perdidas llegaron a las etapas que pasaron? → R: sí, hasta la más lejana en que estuvieron;
  una ganada llegó a todas.
- P: ¿Comparar con el período anterior como Chatwoot? → R: no por ahora: con pocos datos la flecha
  confunde.
- P: ¿Página propia o pestaña de Informes? → R: propia, junto al tablero: usa el mismo embudo y
  permisos, y no carga en Informes lo que solo usan quienes venden.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- Las cuatro consultas viven en `db/queries/deals/deals.sql` (`ReportReached`, `ReportOutcomes`,
  `ReportLostReasons`, `ReportOwners`); «llegó» une la etapa actual con los `to_stage` del historial
  y toma la posición más lejana.
- Lo abierto hoy reutiliza `Totals` con un `ClosedSince` en el futuro.
- Para probar: [guía del embudo](../../docs/guides/deals/README.md), Paso 10.
