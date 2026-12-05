# ADR-0006 · Multi-tenancy con esquema compartido + RLS

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Filas con `tenant_id`, FK compuestas y RLS como defensa en profundidad. Instalaciones self-hosted usan el mismo modelo con uno o pocos tenants.

## Alternativas consideradas
Esquema por tenant; base de datos por tenant (solo para enterprise con requisito contractual).

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
