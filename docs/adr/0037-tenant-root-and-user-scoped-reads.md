# ADR-0037 · Tabla de empresas global y lectura de membresías por persona con RLS

**Estado:** Accepted (Diego, 2026-12-07) · **Fecha:** 2026-12-07 · Complementa [ADR-0006](0006-shared-schema-tenancy.md) y la [spec 0002](../../specs/0002-platform-foundation/spec.md) §5.

## Contexto
La 0002 fuerza RLS en toda tabla con `tenant_id`: una transacción solo ve las filas de la empresa fijada con `tx.WithTenant`, y `tx.WithoutTenant` no ve ninguna. La [spec 0004](../../specs/0004-tenancy-memberships/spec.md) tiene tres casos que no encajan:
1. **"Mis empresas"**: tras el login la sesión no tiene empresa activa y hay que listar las membresías de la persona en **todas** sus empresas.
2. **Crear una empresa y su primer admin** de forma atómica: la fila de la empresa y la membresía deben ir en la misma transacción.
3. **Aceptar una invitación** desde un enlace, sin sesión ni empresa activa: hay que encontrar la invitación por su token.

## Decisión
- **`tenants` es una tabla global** (sin `tenant_id`, sin RLS), como `users`: es la raíz del aislamiento y solo guarda configuración (nombre, idioma, zona horaria). Nunca guardará datos de clientes finales; estos van en tablas con `tenant_id`.
- **`memberships` lleva RLS de empresa y, además, una política `FOR SELECT` por persona**: `user_id = NULLIF(current_setting('app.user_id', true), '')::uuid`. `platform/tx` añade `tx.ForUser(ctx, reason, fn)`, que abre una transacción **sin empresa** con `app.user_id` = el usuario autenticado del `ctx` (nunca un valor del payload). La política es solo de lectura: escribir sigue exigiendo la empresa. El test de esquema de la 0002 acepta esta excepción solo para tablas de una lista explícita (`memberships`) y solo con políticas `FOR SELECT` que usen `app.user_id`.
- **Crear una empresa** abre `tx.WithTenant` con el id recién generado: la tabla global `tenants` se escribe en esa misma transacción junto con la membresía.
- **El token de invitación lleva dentro el id de la empresa** (`base64url(tenant_id ‖ secreto)`). El servidor abre `tx.WithTenant` con ese id y busca el hash del token completo. Un id cambiado no encuentra nada: el secreto es la prueba, el id solo dice dónde buscar.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| `tenants` con RLS por `id` | Uniforme con el resto | Listar nombres de "mis empresas", `/setup` y la creación necesitarían otra excepción igual |
| `memberships` global sin RLS | Simple | Rompe la regla "toda tabla con `tenant_id` lleva RLS"; un olvido expone miembros de otras empresas |
| Tabla índice global duplicada (`user_tenants`) | Sin tocar políticas | Dos fuentes de verdad que pueden divergir |
| Rol de BD privilegiado con `BYPASSRLS` para estos casos | Sin cambiar políticas | Otra credencial en el proceso; cualquier fallo de código salta todo el aislamiento |
| Invitación buscada sin empresa (tabla global de tokens) | URL más corta | Otra tabla con `tenant_id` sin RLS o con nombre de columna camuflado |
| **Elegida:** `tenants` global + política de lectura por persona + empresa dentro del token | Mínima excepción, comprobada por test, solo lectura | `platform/tx` gana un tercer modo y el test de esquema una lista de excepciones |

## Consecuencias
- Positivas: "mis empresas" no necesita privilegios especiales; crear empresa y `/setup` son atómicos; el aislamiento de escritura no cambia.
- Negativas: un tercer modo de transacción (`ForUser`) y una excepción en el test de esquema.
- Riesgos: que alguien añada otra política por persona sin necesidad → la lista del test es explícita y cambiarla exige una ADR; que `tenants` acabe guardando datos sensibles → regla en `DOMAIN_MODEL.md` y revisión del `architect`.

## Cómo se verifica
- Test de esquema: toda tabla con `tenant_id` tiene RLS forzada; las únicas políticas sin `app.tenant_id` son `FOR SELECT` con `app.user_id` en tablas de la lista.
- Integración: con `tx.ForUser`, una persona solo ve sus membresías, no ve las de otra y no puede insertar, actualizar ni borrar ninguna.
- Integración: un token de invitación de la empresa B con el id cambiado a A → `invalid_token`.

## Referencias
- [chatwoot-tenancy-memberships.md](../research/chatwoot-tenancy-memberships.md) §4 (Chatwoot filtra solo en la aplicación).
- PostgreSQL, políticas permisivas combinadas con OR: https://www.postgresql.org/docs/current/sql-createpolicy.html
