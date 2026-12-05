# ADR-0001 · Go para el backend

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Usar Go para el backend por su modelo de concurrencia, despliegue en un único binario (clave también para self-hosted), ecosistema y mantenibilidad.

## Alternativas consideradas
Node/TypeScript (un solo lenguaje, peor para CPU y concurrencia); Elixir (excelente en tiempo real, menor base de talento); Rust (rendimiento, curva de aprendizaje alta).

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
