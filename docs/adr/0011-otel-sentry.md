# ADR-0011 · OpenTelemetry y Sentry

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
OpenTelemetry para trazas/métricas con W3C Trace Context; Sentry para errores. En self-hosted, Sentry es opcional y configurable (o GlitchTip).

## Alternativas consideradas
Solo logs; APM propietario.

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
