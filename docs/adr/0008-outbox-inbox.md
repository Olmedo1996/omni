# ADR-0008 · Transactional Outbox e Inbox

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Eventos registrados en la misma transacción que el cambio de negocio; consumidores idempotentes con deduplicación. Implementación concreta en ADR-0016.

## Alternativas consideradas
Publicar a un broker tras el commit (pierde eventos si el proceso cae).

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
