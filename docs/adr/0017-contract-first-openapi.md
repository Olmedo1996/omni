# ADR-0017 · Contract-first OpenAPI con oapi-codegen y Orval

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
El YAML en `contracts/openapi/` es la fuente de verdad. `oapi-codegen` genera interfaces strict server en Go; Orval genera cliente, hooks de TanStack Query y mocks MSW. CI falla si lo generado está desactualizado.

## Alternativas consideradas
Code-first (generar OpenAPI desde anotaciones Go): impide que el frontend empiece antes que el backend.

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
