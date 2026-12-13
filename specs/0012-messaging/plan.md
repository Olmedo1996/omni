# Plan 0012
1. Migración `messages` + consultas sqlc (`db/queries/conversations/messages.sql`).
2. Dominio: estados de entrega monótonos y validación (`domain/message.go`).
3. App: `Send`, `Messages`, `RecordIncoming`, `ApplyDelivery`, `Deliver`, `GiveUp`; puertos `MessageRepository`, `Enqueuer`, `Deliverer`.
4. Adaptadores: `postgres/messages.go`, `jobs/jobs.go` (River), `http` (2 operaciones del contrato).
5. Bootstrap: `conversationSink` guarda mensajes y aplica estados; `simulatorDeliverer`; workers.
6. Aislamiento: operaciones, tabla (semilla) y job.
7. Tests e2e y de concurrencia.
