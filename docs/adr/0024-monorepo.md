# ADR-0024 · Monorepo: Go en la raíz y web/ como workspace pnpm

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Un repositorio con un único módulo Go (`cmd/`, `internal/`) y `web/` con apps y packages pnpm. Versiones fijadas con mise.

## Alternativas consideradas
Repos separados backend/frontend (contratos desincronizados).

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
