# ADR-0013 · Sin CQRS/event sourcing completos al inicio

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Separar comandos y consultas donde ayude, con persistencia transaccional normal. Read models solo cuando se justifiquen.

## Alternativas consideradas
Event sourcing completo.

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
