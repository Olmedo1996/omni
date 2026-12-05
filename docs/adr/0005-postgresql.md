# ADR-0005 · PostgreSQL como sistema de registro (pgx + sqlc)

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
PostgreSQL para todos los datos transaccionales; SQL explícito y tipado con pgx + sqlc; migraciones goose.

## Alternativas consideradas
ORM (GORM/ent): menos control de SQL y locking; MySQL.

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
