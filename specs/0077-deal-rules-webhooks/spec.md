# 0077 · Reglas al mover oportunidades y webhooks de oportunidades

**Estado:** Approved · **Módulo dueño:** deals (con automations y webhooks) · **Fecha:** 2027-01-02

## 1. Problema
El embudo (spec 0060) dejó para después dos cosas: que mover una tarjeta haga algo (una nota de
bienvenida al ganar, una etiqueta, asignar la conversación a quien factura) y que un sistema externo
se entere de los cambios (un CRM, una planilla). Hoy todo eso es a mano. La
[investigación](../../docs/research/chatwoot-deal-rules.md) resume qué hacen Chatwoot y libredesk
(ninguno tiene oportunidades).

## 2. Objetivos / No objetivos
**Objetivos**
1. Evento de reglas **Una oportunidad cambia de etapa**, con la condición **Etapa de la oportunidad**
   (en / no en) y todas las acciones de conversación.
2. Siete eventos de webhooks: `deal.created`, `deal.updated`, `deal.stage_changed`, `deal.won`,
   `deal.lost`, `deal.reopened` y `deal.deleted`.

**No objetivos**
- Reglas sobre oportunidades sin conversación, acciones sobre la oportunidad (mover, cambiar
  responsable) y esperas («lleva 7 días en Propuesta»): después.
- Condiciones sobre valor o responsable de la oportunidad.

## 3. Actores, tenant y permisos
- Crear reglas: `automations.manage`, como todas. Crear webhooks: `integrations.manage`.
- El evento nace de quien mueve la tarjeta (`deals.write`); la evaluación corre en el worker con
  la empresa del trabajo.

## 4. Flujos
1. La admin crea la regla «Venta ganada»: evento **Una oportunidad cambia de etapa**, condición
   **Etapa de la oportunidad en Ventas · Ganada**, acciones nota interna y etiqueta «cliente». La
   activa.
2. Ana arrastra una oportunidad ligada a una conversación a **Ganada**.
3. Segundos después la conversación tiene la nota y la etiqueta; el CRM recibe `deal.won`.

## 5. Reglas
- El evento corre cuando una persona cambia la etapa: mover a otra columna, ganar, perder o
  reabrir. Reordenar dentro de la columna no es un cambio. Crear una oportunidad no corre reglas.
- La regla actúa sobre la conversación ligada; sin conversación no hay evaluación.
- **Etapa de la oportunidad** solo existe con este evento; compara la etapa a la que llegó.
- Los webhooks salen en la misma transacción que el cambio, sin bandeja: un webhook filtrado por
  bandejas también los recibe, como los de contactos.
- El cuerpo trae `id`, `title`, `pipeline_id`, `pipeline_name`, `stage_id`, `stage_name`,
  `from_stage_id` (en los movimientos), `status`, `amount_cents`, `currency`, `contact_id`,
  `conversation_id`, `owner_id`, `expected_close_on`, `lost_reason` y `closed_at`. Nunca las notas.

## 6. Concurrencia e idempotencia
- La evaluación es un trabajo único por el id del evento del historial; un reintento no actúa dos
  veces (cada regla registra su corrida bajo el bloqueo de la conversación, como las demás).
- El movimiento ya usa bloqueo optimista (spec 0060): un conflicto no publica nada.

## 7. Contratos
- `AutomationEvent` suma `deal_stage_changed`; `AutomationCondition.field` suma `deal_stage`
  (operadores `in` y `not_in`, ids de etapas).
- `WebhookEvent` suma los siete eventos.

## 8. Datos
Migración que amplía el `CHECK` de `automation_rules.event`. Sin tablas nuevas.

## 9. UX
- En el editor de reglas, el evento nuevo y la condición con las etapas como «Embudo · Etapa».
- En el formulario de webhooks, los siete eventos con sus nombres; la ayuda de bandejas dice que
  los de contactos y oportunidades siempre se envían.

## 10. Observabilidad y auditoría
Las corridas quedan en el historial de la regla y las entregas en el del webhook, como siempre.

## 11. Tests
- Dominio: la condición (en, no en, sin movimiento) y que solo vale con su evento.
- Integración: mover a Calificado no actúa, mover a Ganada pone nota y etiqueta una vez, reabrir y
  perder no actúan, una oportunidad sin conversación no evalúa; los siete eventos llegan al
  webhook filtrado por bandeja con su cuerpo.
- Panel: el evento y la condición en el dominio de reglas.

## 12. Criterios de aceptación
- [ ] Dada la regla de Ganada, cuando gano una oportunidad de una conversación, veo la nota.
- [ ] Dada una oportunidad sin conversación, ganarla no corre reglas pero avisa al webhook.
- [ ] Dado un webhook de oportunidades, recibe cada cambio una vez.

## 13. Rollout
Migración directa. Sin flag.

## 14. Clarificaciones
- P: ¿Reglas propias en cada etapa o el motor de reglas? → R: el motor de reglas: ya tiene
  acciones, historial, límites y prueba, y no se duplica una segunda forma de automatizar.
- P: ¿Qué conversación, si la oportunidad no tiene? → R: ninguna; elegir la última del contacto
  podría escribir en una conversación que no es de esa venta.
- P: ¿Los webhooks respetan el filtro de bandejas? → R: no aplica: una oportunidad no es de una
  bandeja, igual que un contacto.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- `deals/app/hooks.go` publica los webhooks y avisa a las reglas; `automations.Module.Deals()` es
  el adaptador y `bootstrap` los conecta.
- Para probar: [guía del embudo](../../docs/guides/deals/README.md), Paso 11.
