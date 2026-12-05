# ADR-0022 · Concurrencia optimista con version y ETag/If-Match

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Agregados editables con columna `version`; la API devuelve ETag y exige If-Match en PATCH; conflicto = 409.

## Alternativas consideradas
Último en escribir gana (pierde cambios en silencio); locks pesimistas largos.

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
