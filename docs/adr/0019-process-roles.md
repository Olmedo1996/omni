# ADR-0019 · Roles de proceso api, ingest, worker y realtime

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Un único binario con subcomandos `api`, `ingest`, `worker`, `realtime`, `migrate` y `all` (todo en un proceso, para desarrollo y self-hosted pequeño).

## Alternativas consideradas
Un único proceso siempre (sin aislamiento de fallos); servicios separados (complejidad prematura).

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
