# ADR-0025 · Canal simulador como proveedor de primera clase

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Adaptador `simulator` que emite webhooks firmados reales y permite inyectar duplicados, desorden, retrasos, timeouts y errores. Se usa en tests, demos y pruebas de carga.

## Alternativas consideradas
Probar solo contra proveedores reales (lento, caro, no reproducible).

## Consecuencias
- Positivas: el núcleo se prueba sin proveedores reales; duplicados, desorden y firmas malas son reproducibles (semilla); la misma herramienta sirve a la prueba de carga (0016).
- Negativas: hay que mantenerlo alineado con lo que hacen los proveedores reales (su comportamiento se valida con los fixtures de cada canal).
- Riesgo: que un entorno de producción acepte conexiones falsas. Mitigación: `SIMULATOR_ENABLED` es `false` por defecto en producción.

## Cómo se verifica
Specs 0009 (implementada): tests de `channels` y `channels/simulator`, `TestLoad_SimulatorEnabled`, regla depguard `channels-providers`.
