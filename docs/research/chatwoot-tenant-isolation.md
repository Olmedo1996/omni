# Chatwoot: aislamiento entre cuentas

Investigación para la spec 0005 `tenant-isolation-suite`. Copia local `c9204f1e84` (2026-12-04), solo lectura. "Cuenta" (account) en Chatwoot = empresa en omni. Es una revisión acotada, no una auditoría.

## 1. Cómo aísla

| Capa | Qué hace | Evidencia |
|---|---|---|
| API | La cuenta llega **en la URL**; se comprueba que la persona sea miembro y cada controlador debe consultar a través de `Current.account` | `app/controllers/concerns/ensure_current_account_helper.rb` |
| Base de datos | Solo filtros en la aplicación, sin RLS. Unas 30 tablas de `db/schema.rb` no tienen `account_id` (p. ej. `contact_inboxes`, `inbox_members`, `team_members`, `taggings`, `article_embeddings`); hay 20 `add_foreign_key` en total | `db/schema.rb` |
| Tiempo real | Se escucha el canal `pubsub_token` de la persona y `account_<id>`; la cuenta la pide el cliente y se valida contra sus cuentas | `app/channels/room_channel.rb` |
| Caché (Redis) | Unas claves llevan `ACCOUNT::<id>`; otras solo el id de la conversación o del inbox (no chocan porque los ids son globales y secuenciales) | `lib/redis/redis_keys.rb` |
| Adjuntos | `url_for(file)` de ActiveStorage; su ruta por defecto en Rails no comprueba cuenta (quien tiene la URL firmada descarga) | `app/models/attachment.rb` |
| Tests | Hay casos sueltos de "otra cuenta" dentro de specs concretas. No encontré una suite común que obligue a cada endpoint nuevo a cubrirlos | `spec/**` |

## 2. Fallos publicados

| Fallo | Causa | Enlace |
|---|---|---|
| Un admin podía mover portales, reglas, macros y canales a otra cuenta (< 4.9.0) | `account_id` aceptado en el cuerpo de la petición | [CVE-2026-72719](https://osv.dev/vulnerability/CVE-2026-72719) |
| Un bot accedía a contactos y conversaciones de otra cuenta (< 4.17.0) | id ajeno (`source_id`) no comprobado contra la cuenta | [VulnCheck](https://www.vulncheck.com/advisories/chatwoot-before-4.17.0-cross-account-authorization-bypass-via-source-id) |
| Un admin enganchaba integraciones a inboxes de otra cuenta (< 4.20.0) | `inbox_id` ajeno aceptado | [VulnCheck](https://www.vulncheck.com/advisories/chatwoot-before-4.20.0-cross-account-inbox-reference-via-integration-hook-creation) |
| Inyección SQL en filtros y exportación de contactos, con lectura de otras cuentas | valor del usuario interpolado en SQL; sin segunda barrera en la BD | [GHSL-2026-059](https://securitylab.github.com/advisories/GHSL-2026-059_Chatwoot/) |

## 3. Casos que la suite de omni debería cubrir

1. Id ajeno en la **ruta** y también en el **cuerpo** (referencias a objetos de otra empresa).
2. `tenant_id` colado en el cuerpo o la URL: se ignora o se rechaza.
3. Lecturas y listados: ninguna respuesta a A contiene datos de B (incluye filtros, búsqueda y exportaciones cuando existan).
4. La BD rechaza leer, escribir y **referenciar** filas de otra empresa aunque la aplicación se equivoque.
5. Jobs y eventos con una empresa distinta de la de sus datos.
6. Claves de caché y suscripciones de tiempo real separadas por empresa.
7. Que sea imposible añadir un endpoint, tabla o job sin declararlo en la suite.
