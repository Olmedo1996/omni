# Chatwoot: mensajes programados (spec 0083)

Chatwoot v4.21.0, sin `enterprise/`.

- **No hay mensajes programados dentro de una conversación.** `Message` no tiene hora de envío
  (`app/models/message.rb`); lo único programado son las campañas (`campaigns.scheduled_at`, `db/schema.rb`).
- **Campañas de una vez** (`app/models/campaign.rb`): `TriggerScheduledItemsJob`
  (`app/jobs/trigger_scheduled_items_job.rb`) busca cada minuto las campañas activas con `scheduled_at` en los
  últimos 3 días y las dispara.
- Para seguir a un cliente, el agente pospone la conversación o pone un recordatorio, y vuelve a escribir a mano.

| Problema en Chatwoot | En Omni |
|---|---|
| No se puede dejar escrita una respuesta para mañana. | Programar desde el editor, con atajos. |
| Una campaña cuya hora pasó hace más de 3 días (trabajos caídos) no sale nunca, sin aviso. | El trabajo toma todo lo vencido; lo que no puede salir queda marcado con su motivo. |
| Un seguimiento escrito antes sale aunque el cliente ya respondió. | Por defecto se salta si el contacto escribió después. |
| Un reintento puede repetir un mensaje. | El envío lleva un id propio por mensaje programado. |
