# ADR-0016 · River como sistema de jobs y outbox interno

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Usar River (cola sobre PostgreSQL). Los jobs se encolan con `InsertTx` en la misma transacción que el cambio de negocio, lo que implementa el outbox sin publicador propio. Colas separadas por tipo con concurrencia acotada.

## Alternativas consideradas
Outbox + publicador propio; Asynq (depende de Redis); NATS JetStream (otra pieza de infraestructura, se reserva para fanout/streaming a gran escala).

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
