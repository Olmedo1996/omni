---
name: db-migration
description: Crea una migración goose nueva y segura (compatible hacia atrás, con tenant_id, índices y RLS) y las consultas sqlc asociadas. Usar cuando una tarea necesita cambiar el esquema de PostgreSQL.
argument-hint: <cambio, p.ej. "add webhook_receipts table">
disable-model-invocation: true
---
Cambio: $ARGUMENTS

1. Lee `docs/MULTITENANCY_SECURITY.md`, ADR-0006, ADR-0018 y las últimas migraciones de `migrations/` para seguir el estilo.
2. Nunca edites una migración que ya esté en `origin/main` (el hook lo bloquea). Crea una nueva: `goose -dir migrations create <snake_case_name> sql`.
3. Reglas del esquema:
   - Tablas de negocio: `id uuid PRIMARY KEY` (UUIDv7 generado en la app), `tenant_id uuid NOT NULL` con FK, `created_at`/`updated_at timestamptz`, `version bigint NOT NULL DEFAULT 1` si se edita concurrentemente.
   - Las invariantes van en la BD: `UNIQUE`, `CHECK`, índices parciales (p. ej. una conversación activa por contacto+inbox).
   - Índices que empiezan por `tenant_id`. En tablas grandes, `CREATE INDEX CONCURRENTLY` en una migración aparte con `-- +goose NO TRANSACTION`.
   - RLS: `ENABLE ROW LEVEL SECURITY` + `FORCE` + política por `current_setting('app.tenant_id')`.
   - Compatible hacia atrás (expand → migrate → contract): añadir columnas como NULL o con DEFAULT; renombrar/borrar en una migración posterior.
   - Bloque `-- +goose Down` que funcione.
4. Consultas en `db/queries/<modulo>/*.sql` con anotaciones sqlc; filtra siempre por `tenant_id` aunque haya RLS.
5. Ejecuta `make gen`, `make migrate` y `make test-int`. Comprueba que `goose down` y `up` de nuevo funcionan.
6. Informa: tablas/índices/constraints creados, riesgos de bloqueo en producción y cómo se mitigan.
