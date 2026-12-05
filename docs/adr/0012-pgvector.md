# ADR-0012 · pgvector para recuperación de IA

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
pgvector dentro del módulo `ai` con embeddings por tenant. No es dependencia del núcleo de mensajería.

## Alternativas consideradas
Base vectorial separada (Qdrant, Pinecone) antes de medir necesidad.

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
