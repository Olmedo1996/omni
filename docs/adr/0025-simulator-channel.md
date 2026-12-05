# ADR-0025 · Canal simulador como proveedor de primera clase

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Adaptador `simulator` que emite webhooks firmados reales y permite inyectar duplicados, desorden, retrasos, timeouts y errores. Se usa en tests, demos y pruebas de carga.

## Alternativas consideradas
Probar solo contra proveedores reales (lento, caro, no reproducible).

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
