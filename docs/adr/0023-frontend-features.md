# ADR-0023 · Frontend por features con API pública y límites verificados

**Estado:** Proposed · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Cada feature expone `index.ts`; capas internas api/model/realtime/ui/containers. `eslint-plugin-boundaries` en CI.

## Alternativas consideradas
Organización por tipo (components/, hooks/, services/): acopla todo con todo.

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
