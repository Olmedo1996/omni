# ADR-0010 · WebSockets para tiempo real

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
WebSockets para actualizaciones de la UI de agentes; el gateway realtime no es dueño de estado de dominio.

## Alternativas consideradas
SSE (unidireccional, suficiente para algunos casos); polling.

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
