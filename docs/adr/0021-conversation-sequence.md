# ADR-0021 · Secuencia por conversación como orden canónico

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
`conversations.last_seq` incrementado con `UPDATE ... RETURNING` en la transacción de inserción; `UNIQUE (conversation_id, seq)`. El timestamp del proveedor se guarda aparte.

## Alternativas consideradas
Ordenar por timestamp de llegada o del proveedor (no determinista).

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
