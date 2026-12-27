# 0060 · Embudo de ventas (Kanban)

**Estado:** Approved · **Módulo dueño:** `deals` · **Fecha:** 2026-12-27

## 1. Problema
El equipo atiende clientes que están por comprar y no tiene dónde seguir esa venta: hoy usaría etiquetas, que se mezclan con las de soporte, no guardan valor ni fecha y no muestran cuánto hay en juego. Chatwoot no lo resuelve (ver `docs/research/sales-pipeline-chatwoot-libredesk.md`). Es el punto 8 de `docs/plan/07_IDEAS_DESPUES_DEL_MVP.md`.

## 2. Objetivos / No objetivos
Objetivos:
- Embudos con etapas propias por empresa; uno por defecto («Ventas») creado la primera vez.
- Oportunidades con título, contacto, conversación opcional, valor, moneda del embudo, fecha de cierre esperada, responsable y notas.
- Tablero Kanban: columnas por etapa con cantidad, suma y valor ponderado; arrastrar y soltar y mover con teclado; filtro «mías» y búsqueda por título o contacto.
- Ganar o perder (con motivo), reabrir, historial de cambios de etapa.
- Crear y ver oportunidades desde la ficha del contacto y el panel de la conversación.

No objetivos (por ahora):
- Productos, cotizaciones o líneas de pedido.
- Automatizaciones por etapa (reglas que se disparan al mover) y webhooks de oportunidades.
- Informe del embudo en Informes (tasa de conversión, tiempo por etapa): queda para una segunda parte; los datos del historial ya lo permiten.
- Varias monedas en un mismo embudo.

## 3. Actores, tenant y permisos
- `deals.read`: ver embudos y oportunidades. Administradores, supervisores y agentes.
- `deals.write`: crear, editar, mover, ganar, perder, reabrir y borrar oportunidades. Administradores, supervisores y agentes.
- `deals.manage`: crear, renombrar, ordenar y archivar embudos y etapas. Administradores.
- `deals.manage` se puede dar a un rol personalizado (spec 0056); `deals.read` y `deals.write` ya los tiene el agente, base de todo rol personalizado. Sin permiso: 403 y la sección no aparece en el menú.
- Todo vive en la empresa de la sesión (RLS). Un contacto, una conversación o un responsable de otra empresa no existe: 422 con el campo.

## 4. Flujos
### Principal
1. Menú lateral → **Embudo**. La primera vez se crea «Ventas» con las etapas Nuevo (10 %), Calificado (25 %), Propuesta (50 %), Negociación (75 %), Ganada y Perdida.
2. **Nueva oportunidad**: título, contacto (buscador), valor, fecha de cierre, responsable (por defecto quien la crea), etapa (por defecto la primera).
3. Arrastrar la tarjeta a otra columna, o con la tarjeta enfocada `Alt+→` / `Alt+←`, la mueve; dentro de la columna se puede ordenar.
4. Soltar en **Ganada** la cierra ganada; en **Perdida** pide el motivo (lista corta o texto libre) y la cierra perdida.
5. En la ficha del contacto, sección **Oportunidades** (abiertas primero) con **Nueva oportunidad**. En el panel de la conversación, lo mismo, y la nueva queda ligada a esa conversación.

### Alternativos y de fallo
- Dos personas mueven la misma tarjeta: la segunda recibe 409 y el tablero se recarga.
- Se borra o fusiona el contacto: las oportunidades pasan al contacto que queda (fusión) o se borran con él (borrado).
- Se archiva una etapa con oportunidades abiertas: 409 `stage_not_empty`; hay que moverlas antes.
- Se archiva un embudo: deja de verse en el selector; sus oportunidades se conservan y se pueden ver en la ficha del contacto.

## 5. Reglas de negocio e invariantes
- Cada embudo tiene entre 2 y 20 etapas; exactamente una de tipo `won` y una de tipo `lost`, siempre al final y en ese orden; las demás son `open`.
- Una oportunidad está en una etapa de su embudo; su estado (`open`, `won`, `lost`) es el tipo de su etapa. `closed_at` se fija al pasar a ganada o perdida y se borra al reabrir.
- Perder exige un motivo (hasta 200 caracteres).
- Valor: entero en centavos, de 0 a 10^13; moneda ISO 4217 del embudo (por defecto la de la empresa o USD).
- Título: 1 a 200 caracteres. Notas: hasta 5000.
- Probabilidad por etapa abierta: 0 a 100. Ganada vale 100, perdida 0. Valor ponderado = valor × probabilidad.
- El responsable debe ser miembro activo de la empresa; si deja la empresa, queda sin responsable.

## 6. Concurrencia e idempotencia
- Toda edición y todo movimiento lleva `version` (bloqueo optimista): 409 `version_conflict`.
- Orden dentro de la columna: `position` numérico; mover calcula el punto medio entre las vecinas que manda el cliente (`before_id`/`after_id`) con la fila de la etapa bloqueada (`FOR UPDATE`). Si el hueco es menor que 1e-6, la etapa se renumera en la misma transacción.
- Crear el embudo por defecto: un índice único parcial «un embudo por defecto por empresa» con `ON CONFLICT DO NOTHING`; dos pestañas a la vez crean uno.
- Crear oportunidad acepta `Idempotency-Key` como el resto de la API.

## 7. Contratos
API bajo `/api/v1`:
- `GET/POST /pipelines`, `GET/PUT /pipelines/{id}` (`archived: true` archiva), `PUT /pipelines/{id}/stages` (lista completa: crear, renombrar, ordenar, archivar).
- `GET /pipelines/{id}/board?mine=true&q=…`: etapas con `count`, `amount_cents`, `weighted_cents` y las primeras 50 tarjetas de cada una (en Ganada y Perdida, las del mes); `GET /stages/{stage}/deals?cursor=…` para el resto.
- `POST /deals`, `GET/PUT/DELETE /deals/{id}`, `POST /deals/{id}/move` (`stage_id`, `before_id`, `after_id`, `lost_reason`, `version`), `GET /deals/{id}/events`.
- `GET /contacts/{id}/deals`, `GET /conversations/{id}/deals`.
- Errores: 409 `version_conflict`, 409 `stage_not_empty`, 422 con campos (`lost_reason_required`, `stage_not_in_pipeline`, …).
- Realtime: `deals.changed` a la empresa (sin datos), para recargar el tablero abierto.
- Auditoría: crear, borrar, ganar y perder oportunidades; cambios de embudos y etapas.

## 8. Datos
- `pipelines` (tenant, id, name, currency, is_default, position, archived_at, version, timestamps); índice único parcial `(tenant_id) WHERE is_default AND archived_at IS NULL`.
- `pipeline_stages` (tenant, id, pipeline_id, name, kind open|won|lost, probability, position, archived_at).
- `deals` (tenant, id, pipeline_id, stage_id, title, contact_id, conversation_id NULL, owner_id NULL, amount_cents, expected_close_on NULL, notes, lost_reason NULL, position, closed_at NULL, version, created_by, timestamps). Índices por (tenant, stage, position) de abiertas, por contacto y por conversación.
- `deal_events` (tenant, deal, at, actor, from_stage, to_stage, kind created|moved|won|lost|reopened): solo se agregan filas.
- RLS en las cuatro tablas, como el resto.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Etapa de venta | etiqueta a mano | etapa de un embudo | no se mezcla con soporte y guarda historial |
| Valor | no existe (atributo propio, si acaso) | valor y moneda | ver cuánto hay en juego |
| Tablero | no existe | Kanban con totales | lo pide el plan 07 |
| Empresa del contacto | Companies | sin cambios | fuera de alcance |

## 9. UX
- Ruta `/pipeline` (y `/pipeline/$pipelineId`). Arriba: selector de embudo, **Nueva oportunidad**, filtro «Solo mías», búsqueda. Columnas anchas como libredesk, con su total y valor ponderado; Ganada y Perdida plegadas a la derecha con su cantidad del mes.
- Tarjeta: título, contacto, valor, fecha de cierre (en rojo si pasó), avatar del responsable. Clic abre el panel lateral de la oportunidad (formulario en grilla, notas, historial).
- Teclado: `N` nueva oportunidad, flechas para moverse entre tarjetas, `Alt+←/→` cambia de etapa, `Enter` abre.
- Ajustes → Ventas → **Embudos**: lista, crear, renombrar, etapas con su probabilidad, ordenar con arrastrar o con botones subir/bajar.
- Estados: cargando (columnas con esqueleto), vacío («Aún no hay oportunidades»), error de red.
- Todos los textos en es y en, es de referencia.

## 10. Observabilidad y auditoría
- Métrica `omni.deals.moves` por tipo (moved, won, lost, reopened). Logs sin título ni notas. Auditoría de §7.

## 11. Tests
- Unitarios: reglas de etapas, estado por tipo, punto medio y renumeración, motivo de pérdida.
- Integración: embudo por defecto una sola vez, crear, mover con conflicto, ganar, perder sin motivo (422), reabrir, totales del tablero, archivar etapa no vacía (409), fusión de contactos.
- Aislamiento: las cuatro tablas y las rutas nuevas en la suite de `tests/isolation`.
- Concurrencia: dos movimientos a la misma columna a la vez dejan posiciones distintas.
- Web: tablero, mover con teclado, perder pide motivo, sección del contacto.
- E2E: crear una oportunidad y moverla a Ganada.

## 12. Criterios de aceptación
- [ ] Dado un agente, cuando abre Embudo por primera vez, entonces ve «Ventas» con sus seis etapas.
- [ ] Dada una oportunidad, cuando la arrastra a Perdida, entonces se le pide el motivo y queda perdida con ese motivo en el historial.
- [ ] Dado el tablero, cuando hay tres oportunidades de 100, 200 y 300 en Propuesta (50 %), entonces la columna dice 3 · 600 y ponderado 300.
- [ ] Dadas dos personas que mueven la misma tarjeta, la segunda recibe un aviso y ve el tablero actualizado.

## 13. Rollout
Migración nueva, sin cambios en datos existentes. Sin flag: la sección aparece para quien tiene `deals.read`. Los roles propios existentes no reciben los permisos nuevos hasta que el admin los marque.

## 14. Clarificaciones
- P: ¿Oportunidad por contacto o por conversación? → R: por contacto, con la conversación opcional; un cliente puede tener varias ventas y una conversación puede no ser venta (2026-12-27, recomendación propia aprobada según la regla de Diego de 2026-12-24).
- P: ¿Quién puede mover tarjetas? → R: todos los que atienden (agentes incluidos); solo los admins cambian embudos y etapas.
- P: ¿Las cerradas siguen en el tablero? → R: no en las columnas abiertas; Ganada y Perdida se muestran plegadas con lo del mes.

- P: ¿Quién queda de responsable si no se elige? → R: quien crea la oportunidad (`owner_id` ausente o nulo).
- P: ¿Qué ve la ficha del contacto que quedó de una fusión? → R: también las oportunidades de los contactos fusionados con él.
- P: ¿Y si el tablero estaba viejo y la vecina de la tarjeta ya no está en la columna? → R: 422 en `before_id`/`after_id` y el tablero se recarga.

## 15. Preguntas abiertas
Ninguna.

## 16. Implementación
- Orden dentro de la columna con números de punto flotante (hueco 1024); se renumera la columna bajo el bloqueo de la etapa.
- Arrastrar y soltar con la API nativa del navegador, sin dependencias nuevas; el teclado hace lo mismo.
- Guía: `docs/guides/deals/README.md`.
