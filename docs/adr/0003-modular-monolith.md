# ADR-0003 · Monolito modular

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Un único código backend con límites explícitos por módulo. Se extraen servicios solo con justificación medida.

## Alternativas consideradas
Microservicios desde el inicio (coste operativo y de red prematuro, muy malo para self-hosted).

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
