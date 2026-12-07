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
   - RLS en toda tabla con `tenant_id` (spec 0002; el test `TestSchema_TenantTablesHaveForcedRLS` falla si falta), con esta plantilla exacta:
     ```sql
     ALTER TABLE <t> ENABLE ROW LEVEL SECURITY;
     ALTER TABLE <t> FORCE ROW LEVEL SECURITY;
     CREATE POLICY tenant_isolation ON <t>
       USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
       WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
     ```
     `NULLIF(..., '')` evita el error de convertir `''` a `uuid`: sin empresa no pasa ninguna fila. Nada de políticas extra que no usen `app.tenant_id`, vistas sin `WITH (security_invoker = true)` ni funciones `SECURITY DEFINER` en `public`.
     Única excepción (ADR-0037): una política **solo de lectura por persona**, para tablas que aparecen en `userScopedTables` del test de esquema (hoy `memberships`). Se consulta dentro de `tx.ForUser`, que fija `app.user_id` desde la sesión:
     ```sql
     CREATE POLICY <t>_read_own ON <t> FOR SELECT
       USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid);
     ```
     Nunca `FOR ALL`/`INSERT`/`UPDATE`/`DELETE` ni `WITH CHECK` por persona: escribir sigue exigiendo empresa. Añadir una tabla a `userScopedTables` necesita una ADR.
   - Permisos: no hagas `GRANT` a mano. `ALTER DEFAULT PRIVILEGES` (migración del rol `omni_app`) ya da `SELECT, INSERT, UPDATE, DELETE` al usuario de la aplicación sobre las tablas nuevas que crea el dueño.
   - Los repositorios de tablas con empresa consultan siempre dentro de `tx.WithTenant` (toman la transacción con `tx.From(ctx)`).
   - Compatible hacia atrás (expand → migrate → contract): añadir columnas como NULL o con DEFAULT; renombrar/borrar en una migración posterior.
   - Bloque `-- +goose Down` que funcione.
4. Consultas en `db/queries/<modulo>/*.sql` con anotaciones sqlc; filtra siempre por `tenant_id` aunque haya RLS.
5. Ejecuta `make gen`, `make migrate` y `make test-int`. Comprueba que `goose down` y `up` de nuevo funcionan.
6. Informa: tablas/índices/constraints creados, riesgos de bloqueo en producción y cómo se mitigan.
