# 0008 · Bandejas, miembros y conexiones de canal

**Estado:** Implemented (2026-12-12; aprobada por Diego, 2026-12-11) · **Módulos dueños:** inboxes (`internal/modules/inboxes`) e integrations (`internal/modules/integrations`); frontend `web/apps/dashboard/src/modules/inboxes` · **Fecha:** 2026-12-11

> Spec de la Fase 2 en el backlog de la [spec 0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs). Depende de la [0004](../0004-tenancy-memberships/spec.md) (empresa activa, roles, membresías). Cubre In1, In2, In6, In7 e Ig1 de [chatwoot-features.md](../../docs/research/chatwoot-features.md). Investigación: [chatwoot-inboxes-connections.md](../../docs/research/chatwoot-inboxes-connections.md). Decisión de cifrado: [ADR-0040](../../docs/adr/0040-encrypted-provider-credentials.md).
> **Vocabulario:** «empresa» = tenant; **bandeja** = `inbox` (la de atención, no la pantalla ni el «inbox de eventos»); **conexión** = `channel_connection` (el número, bot o buzón concreto). Ver [GLOSSARY](../../docs/GLOSSARY.md).
> **Límite con la 0007 (`contacts`):** esta spec es dueña de la conexión; la 0007 es dueña de `Contact` y `ContactIdentity` y solo **referencia** la conexión. Lo que la conexión promete a la 0007 está en §8 «Qué ofrece una conexión a otras specs». Esta spec **no define contactos**. La 0008 se implementa antes que la 0007.

## 1. Problema

Tras la 0004 hay empresas, miembros y roles, pero no hay **dónde llegan los mensajes**: ninguna spec posterior (simulador, ingesta, conversaciones) puede empezar sin bandejas ni conexiones. En Chatwoot ([investigación](../../docs/research/chatwoot-inboxes-connections.md)):
- Cada canal es una tabla distinta enlazada al inbox de forma polimórfica y **sin claves foráneas**; dos inboxes pueden apuntar al mismo canal.
- El número de WhatsApp o el token del bot son únicos para siempre y solo lo comprueba Rails: dos altas simultáneas no tienen garantía y un número no se libera hasta borrar el canal.
- Las credenciales se cifran **solo si el administrador configuró el cifrado**; si no, quedan en claro (F10 y F12 de [chatwoot-data-model](../../docs/research/chatwoot-data-model.md)).
- `inbox_members` no lleva `account_id` (F9) y su alta tiene efectos en Redis fuera de la base de datos.
- Borrar un inbox es real y asíncrono: destruye conversaciones y mensajes, y la respuesta no dice si terminó.
- «Permitir mensajes tras resolver» solo lo hace cumplir el widget; el resto de canales lo ignora.

## 2. Objetivos / No objetivos

### Objetivos
- **Conexión de canal** (`integrations`): cuenta concreta con un proveedor, con configuración visible y **credenciales cifradas**, estado `active` o `disconnected` y **unicidad de la cuenta entre conexiones activas de toda la plataforma**.
- **Registro de proveedores** (puerto de `integrations`, ADR-0007): cada canal declara sus campos, normaliza el id externo y verifica las credenciales. Esta spec trae el registro; los proveedores llegan con sus specs (0009, 0018, 0019…).
- **Bandeja** (`inboxes`): nombre, ajustes de atención (`reply_policy`, ventana de reapertura, estilo del nombre del remitente), una conexión, miembros.
- Crear bandeja y conexión **en un solo paso**, con verificación del proveedor fuera de la transacción.
- Desconectar, reconectar (mismo id externo, credenciales nuevas) y archivar.
- Visibilidad: el admin ve todo; supervisor y agente solo sus bandejas.
- Token opaco de webhook por conexión y `integrations.ResolveWebhook` para la 0010.
- Cifrado de credenciales obligatorio (`platform/credcrypt`, ADR-0040).
- Pantallas sencillas en el dashboard (Ajustes → Bandejas) en es/en.

### No objetivos (van en la spec indicada)
- Salud de la conexión, caducidad de tokens, **rotación** de secretos y reencriptado de claves → 0017.
- Endpoint HTTP del webhook, `webhook_receipts`, ingesta → 0010. Aquí solo existe la función de resolución.
- Verificación real de WhatsApp, Telegram, widget o email, y su registro en el webhook del proveedor → 0018, 0019, 0021, 0022. El simulador → 0009.
- Eventos de dominio (`ChannelConnected`…) y outbox: ningún módulo los consume y el outbox no existe aún en el código. Los logs de seguridad cubren la trazabilidad (§10), como en la 0004.
- Jobs y eventos realtime.
- «Una sola conversación activa» por bandeja, horario laboral, saludo, estrategia de asignación y SLA: cada spec añade sus columnas cuando las use (0011, 0026, 0028).
- Cambiar una bandeja a **otra cuenta** del proveedor: es otra bandeja. Rotar credenciales de la misma cuenta se hace con «reconectar».
- Desarchivar y borrado real de bandejas. Retención de datos → 0012.
- Equipos y su relación con bandejas → 0023. Límites por plan → billing (Fase 5).
- Plantillas, ventana de 24 h y capacidades de cada canal → specs de canal.

## 3. Actores, tenant y permisos

Permisos nuevos de la lista de la [0004](../0004-tenancy-memberships/spec.md#3-actores-tenant-y-permisos) (`internal/modules/tenancy/domain`):

| Permiso (código) | admin | supervisor | agent |
|---|---|---|---|
| `inboxes.read` · ver bandejas, su conexión (resumen) y sus miembros | ✓ todas | ✓ solo las suyas | ✓ solo las suyas |
| `inboxes.manage` · crear, editar, miembros, desconectar, reconectar, archivar; ver id externo, configuración y URL del webhook | ✓ | — | — |

- **Bandeja «suya»** = la persona está en `inbox_members` (la 0023, equipos, ampliará lo que ve un supervisor, ADR-0030). El admin tiene acceso implícito a todas (como en Chatwoot) pero **no cuenta como miembro** para la asignación (0014, 0026): solo cuentan los miembros explícitos.
- Una bandeja a la que no se tiene acceso o que no existe → 404 `not_found` (mismo cuerpo). Sin permiso `inboxes.manage` en una bandeja a la que sí se tiene acceso → 403 `forbidden`.
- Los miembros ven de la conexión solo `provider` y `status`. El id externo (p. ej. el número), la configuración y la URL del webhook son solo del admin.
- **Empresa:** sale siempre de la sesión validada (0004). El id de empresa nunca viaja en el cuerpo. Los ids de bandeja, de conexión y de persona son ids de objetos y se comprueban contra la empresa activa.
- **Worker:** esta spec no tiene jobs.
- **Webhook (0010):** la empresa y la conexión salen del token (§5), nunca del contenido.

## 4. Flujos

### Listar proveedores
`GET /api/v1/providers` (`inboxes.manage`) → los proveedores **registrados** en este proceso con sus campos: `key`, `fields: [{key, kind: "config"|"secret", required}]`. Sin ninguno registrado → `items: []` y la pantalla dice que todavía no hay canales disponibles. Los textos de cada campo viven en los ficheros i18n del dashboard por clave (`providers.<provider>.fields.<campo>`), no en el servidor.

### Crear bandeja (con su conexión)
1. El admin envía `POST /api/v1/inboxes {name, provider, config, credentials, reply_policy?, reopen_window_days?, sender_name_style?, business_name?, member_ids?}`. Rate limit: 10 por hora y empresa (§5).
2. Validaciones sin red: nombre, ajustes, `provider` registrado (si no, 422 `unknown_provider`), campos exigidos por el proveedor y su formato (`Provider.Normalize`, que devuelve el **id externo normalizado**, la configuración y las credenciales), y que cada `member_ids` sea miembro de la empresa (si no, 422 `invalid_member`; la garantía final es la clave foránea al insertar en el paso 5).
3. Comprobación previa, no autoritativa y **solo de la misma empresa** (bajo RLS no se ven las de otras): si la empresa ya tiene esa cuenta activa se responde `already_connected` sin llamar al proveedor. El choque con **otra** empresa solo se detecta en el `INSERT` del paso 5, después de `Verify`: quien llega ahí ya demostró que controla la cuenta, así que el momento de la respuesta no sirve para sondear cuentas ajenas. La comprobación previa abre una lectura corta con `tx.WithTenant` (sin red) que termina antes de `Verify`.
4. **Fuera de cualquier transacción**: `Provider.Verify` llama al proveedor con un timeout de 10 s. Credenciales rechazadas → 422 `credentials_rejected`. Proveedor caído o timeout → 503 `provider_unavailable`. En ninguno de los dos casos se guarda nada.
5. Una transacción de la empresa: bloquea la fila de `tenants` (`FOR UPDATE`) para contar bandejas (límite §5); `INSERT` de la conexión (`active`, credenciales cifradas, token de webhook), `INSERT` de la bandeja y de los miembros. Si el índice único de cuenta activa se viola → 409 de conflicto de cuenta. Si el nombre está cogido → 409 `inbox_name_taken`. Todo o nada.
6. 201 con la bandeja (incluye `connection` y, para el admin, `webhook_url`; las listas nunca llevan `webhook_url`).

### Ver y editar ajustes
- `GET /api/v1/inboxes` → las bandejas a las que se tiene acceso, no archivadas (`?include_archived=true` solo para admin).
- `GET /api/v1/inboxes/{id}` → una bandeja.
- `PATCH /api/v1/inboxes/{id} {name?, reply_policy?, reopen_window_days?, sender_name_style?, business_name?, version}` (`inboxes.manage`) → `UPDATE … WHERE id = $1 AND version = $v AND archived_at IS NULL`, `version = version + 1` → 200. `version` distinta → 409 `version_conflict`. Archivada → 409 `inbox_archived`.

### Miembros
- `GET /api/v1/inboxes/{id}/members` (`inboxes.read`) → `user_id`, nombre, email, rol de empresa, alta.
- `POST /api/v1/inboxes/{id}/members {user_ids: [...]}` (`inboxes.manage`) → bloquea la bandeja (`FOR SHARE`), comprueba que no está archivada y hace `INSERT … ON CONFLICT DO NOTHING`; idempotente → 200 con la lista. Un id que no es miembro de la empresa → 422 `invalid_member` y no se añade ninguno. Máximo 100 ids por petición.
- `DELETE /api/v1/inboxes/{id}/members/{user_id}` (`inboxes.manage`) → 204, también si no estaba.
- No existe «reemplazar todos»: dos admins a la vez no se pisan.
- Quitar a alguien de la empresa (0004) lo quita de todas las bandejas, en la misma sentencia (§8).
- Una bandeja sin miembros es válida (solo el admin accede); la pantalla lo avisa.

### Desconectar
`POST /api/v1/inboxes/{id}/disconnect` (`inboxes.manage`) → en una transacción que primero lee la bandeja (inexistente o ajena → 404) y después: `UPDATE channel_connections SET status = 'disconnected', credentials y token = NULL … WHERE id = $1 AND status = 'active'`. Libera la cuenta. Repetir → 204. La bandeja y su historial se conservan. No se llama al proveedor (cerrar el webhook allí es de cada spec de canal).

### Reconectar
`POST /api/v1/inboxes/{id}/reconnect {config?, credentials}` (`inboxes.manage`):
1. Rate limit como «crear». La transacción (paso 4) empieza **bloqueando la bandeja** (`FOR UPDATE`) y comprueba bajo ese bloqueo que no está archivada (archivada → 409 `inbox_archived`) y que su conexión está `disconnected` (si está `active` → 409 `already_active`). Orden de bloqueos fijo en todos los casos de uso: empresa → bandeja → conexión.
2. `Provider.Normalize` debe devolver **el mismo id externo** de la conexión; si no, 422 `external_id_mismatch` (otra cuenta = otra bandeja).
3. `Provider.Verify` fuera de la transacción (422 `credentials_rejected` / 503 `provider_unavailable`).
4. Transacción: bloqueo de la bandeja (paso 1) y `UPDATE … SET status = 'active', credenciales nuevas, token de webhook **nuevo**, connected_at = now() WHERE id = $1 AND status = 'disconnected'`, dentro de un `SAVEPOINT` para poder consultar quién tiene la cuenta si el índice de cuenta activa se viola (otra empresa o bandeja la tomó entretanto) → 409 de conflicto de cuenta. Sin filas afectadas (alguien reconectó antes) → 409 `already_active`.
5. 200 con la bandeja. La URL del webhook cambia: el admin debe actualizarla en el proveedor.

### Archivar
`POST /api/v1/inboxes/{id}/archive` (`inboxes.manage`) → una transacción: bloquea la bandeja (`FOR UPDATE`), desconecta su conexión si estaba activa y fija `archived_at`. Libera la cuenta y el nombre. Los datos se conservan. Repetir → 204. No hay desarchivar.

### Resolver un webhook (para la 0010, función Go)
`integrations.ResolveWebhook(ctx, token)`: lee el id de empresa del token, abre `tx.WithTenant` con él y busca el SHA-256 del token completo. Devuelve la conexión (empresa, id, proveedor) si está `active`; si el token no existe, es de otra empresa o la conexión está desconectada → `ErrNotFound` (sin distinguir).

### Alternativos y de fallo
- Proveedor caído al crear o reconectar: 503, nada guardado, el formulario conserva lo escrito.
- PostgreSQL caído: 503. Valkey caído: el rate limit deja pasar con warning (0002).
- Clave de cifrado desconocida (`key_id` que ya no está configurado): las listas no descifran nada y siguen funcionando; `GET /inboxes/{id}` devuelve `webhook_url: null` y deja un log de nivel error sin datos (no un 500), de modo que el admin puede abrir la bandeja y reconectar con credenciales nuevas, que se cifran con la clave vigente.
- Quitan al admin de la empresa mientras edita: la siguiente petición recibe 403 (0004).
- Dos pestañas editan los ajustes: la segunda recibe 409 `version_conflict`.

## 5. Reglas de negocio e invariantes

- **Una conexión por bandeja y una bandeja por conexión.** `inboxes.connection_id` es `NOT NULL UNIQUE`. La conexión nace con su bandeja (se crean juntas) y archivar la desconecta; nunca se borra. El módulo `integrations` no conoce las bandejas.
- **Cuenta única entre activas.** `UNIQUE (provider, external_id) WHERE status = 'active'`, en **toda la plataforma** (no por empresa). El `external_id` lo normaliza el adaptador (p. ej. `phone_number_id` de WhatsApp, id numérico del bot de Telegram, dirección de correo en minúsculas) y es **inmutable**. Nunca es un secreto: no se usa el token del bot como id externo.
- **Conflicto de cuenta.** Si la conexión activa que choca es de **la misma empresa** (visible por RLS) → 409 `already_connected` con `inbox_id` de la bandeja (en `meta.inbox_id` del problema: `Problem` gana un campo opcional `meta` de texto a texto, solo en respuestas 4xx) (`integrations` devuelve el `connection_id` y `inboxes` lo traduce a bandeja). Si no es visible → 409 `external_id_in_use` con cuerpo fijo que no dice de quién es la cuenta más allá de «ya está en uso». El cuerpo del 409 `external_id_in_use` es siempre el mismo.
- **Sin acaparar números.** `Verify` debe demostrar que quien conecta controla la cuenta (WhatsApp: el token funciona para ese `phone_number_id`). Una bandeja nueva no se crea si el proveedor no lo confirma. Un proveedor que no pueda verificar propiedad no debe usar unicidad global; la spec de ese canal lo decide.
- **Estados de conexión:** `active` ↔ `disconnected`. `active` exige credenciales y token de webhook; `disconnected` los tiene `NULL` (CHECK). El estado no se retrocede a un tercer estado en esta spec (salud → 0017).
- **La fila de la conexión no se borra** (solo con la empresa, Fase 5): su `id` es estable para las identidades de contacto de la 0007.
- **Ajustes de la bandeja:**
  - `name`: 1–100 caracteres tras recortar, sin caracteres de control; **único entre las no archivadas** sin distinguir mayúsculas (`citext`).
  - `reply_policy`: `open` (por defecto) o `assignee_only` (ADR-0030).
  - `reopen_window_days`: entero 0–365, por defecto 7. **0 = nunca reabre**: un mensaje tras resolver crea siempre una conversación nueva (ADR-0029). La aplican la 0011 y la 0012; esta spec solo la guarda. Cubre In6.
  - `sender_name_style`: `friendly` (por defecto) o `professional`; `business_name`: ≤100, opcional. Solo se guardan (los usa el email, 0022).
- **Límite de seguridad:** 100 bandejas no archivadas por empresa (422 `inbox_limit_reached`), contadas bajo el `FOR UPDATE` de `tenants`. Un plan de billing lo sustituirá.
- **Miembros:** único `(inbox_id, user_id)`; la persona debe tener membresía en la empresa (clave foránea compuesta). Se pueden añadir admins, supervisores y agentes. Cambiar el rol de empresa no cambia la pertenencia.
- **Credenciales:**
  - Se guardan cifradas (ADR-0040) con AAD de longitud fija = `tenant_id` (16 bytes) `‖ connection_id` (16 bytes) `‖ propósito` (`credentials-v1`) y el byte de versión del formato; solo `integrations` descifra. La API **nunca** las devuelve: solo `credentials_set: true|false`.
  - Los campos `kind: "config"` del proveedor (no secretos) van en `config` (jsonb) y los `secret` en el blob cifrado.
  - Nunca en logs, trazas, errores, métricas ni respuestas de error; `Verify` no puede incluir credenciales en los errores que devuelve.
- **Token de webhook:** `base64url(tenant_id 16 bytes ‖ 32 bytes aleatorios)`. En la BD: `webhook_token_hash` (SHA-256, único) para buscar y `webhook_token_enc` (cifrado, AAD `…"webhook-v1"`) para que el admin pueda volver a ver la URL. Cambia al reconectar. Un id de empresa inventado no encuentra nada. **Excepción documentada a «el tenant sale de la sesión o de la conexión validada»:** el id de empresa del token es entrada no autenticada que solo indica dónde buscar el hash (mismo patrón y razonamiento que ADR-0037 para las invitaciones); sin el secreto no da acceso a nada. Los tokens con longitud o base64 inválidos se rechazan **antes** de abrir una transacción. El token revela el id de la empresa a quien conozca la URL (el proveedor); es un identificador no secreto.
- **URL del webhook:** `{APP_PUBLIC_URL}/webhooks/{provider}/{token}`. La ruta queda reservada y el endpoint llega con la 0010.
- **Archivada:** no admite cambios (ajustes, miembros, reconectar). Sus miembros se conservan. No aparece en listas salvo `include_archived`.
- **Rate limit:** crear y reconectar, 10 por hora y empresa (llaman al proveedor).
- **Errores:** sin diferencia entre «no existe» y «no tienes acceso» (404 `not_found`).

## 6. Concurrencia e idempotencia

| Operación concurrente | Qué garantiza | Mecanismo |
|---|---|---|
| Dos empresas conectan la misma cuenta a la vez | Una gana; la otra 409 `external_id_in_use`; una sola conexión activa | Índice único parcial `(provider, external_id) WHERE status = 'active'` (los índices únicos ignoran RLS, así que ven filas de otras empresas) |
| Doble clic o dos pestañas de la misma empresa | Una bandeja; la otra 409 `already_connected` o `inbox_name_taken` | Mismo índice y `UNIQUE (tenant_id, name) WHERE archived_at IS NULL` |
| Dos «crear» a la vez en el límite de 100 | Nunca más de 100 | `SELECT … FROM tenants WHERE id = $1 FOR UPDATE` (tomado después de `Verify`, nunca antes) y recuento en la misma transacción; breve y sin red |
| Desconectar a la vez que reconectar | Un estado coherente; nunca activa y desconectada a la vez | `UPDATE … WHERE status = '…'` (la fila se bloquea mientras se actualiza); el que no afecta filas recibe 409 `already_active` (o 204 al desconectar) |
| Reconectar mientras otra empresa conecta esa cuenta | Una gana; la otra 409 | Índice de cuenta activa |
| Desconectar dos veces / archivar dos veces | Idempotente (204) | `UPDATE` condicional por estado |
| Reconectar a la vez que archivar | Nunca queda una bandeja archivada con la cuenta activa | Ambos bloquean primero la bandeja (`FOR UPDATE`), después la conexión; `Reconnect` comprueba `archived_at` bajo ese bloqueo |
| Añadir miembro a la vez que se archiva | Ningún miembro nuevo en una bandeja archivada | `FOR SHARE` sobre la bandeja y comprobación de `archived_at` |
| Archivar mientras otro edita ajustes | Ninguno pisa al otro | `FOR UPDATE` en archivar; `version` y `archived_at IS NULL` en el `WHERE` de editar |
| Crear bandeja con el nombre de una que se archiva a la vez | Nombre libre solo tras el commit del archivado | Índice único parcial por nombre |
| Añadir miembro a la vez que se quita de la empresa | Nunca queda una pertenencia huérfana | FK compuesta `(tenant_id, user_id) → memberships ON DELETE CASCADE`: el `INSERT` falla (→ 422 `invalid_member`) o el cascade lo borra |
| Añadir el mismo miembro dos veces | Una fila | `INSERT … ON CONFLICT DO NOTHING` |
| Dos admins guardan ajustes a la vez | El segundo 409 `version_conflict` | `version` en el `WHERE` |
| Webhook llega mientras se desconecta | Gana quien llegue primero; después `ErrNotFound` | Lectura transaccional de `status` |

Verificar con el proveedor no se repite dentro de la transacción: la verificación es una comprobación previa y la garantía final es siempre la base de datos. Nada de red dentro de una transacción.

## 7. Contratos

### API (OpenAPI, `contracts/openapi/paths/inboxes.yaml`)
Todas bajo `/api/v1`, problem+json con `code` (0002), CSRF en escrituras (0003), `Cache-Control: no-store`. «Sesión + empresa» como en la 0004 (409 `active_tenant_changed` con `X-Omni-Tenant`). Operaciones de empresa activa bajo `/api/v1/…` usan `TenantForbidden` en su 403 para la suite de aislamiento.

| Método y ruta | Permiso | Éxito | Errores |
|---|---|---|---|
| `GET /providers` | `inboxes.manage` | 200 `{ items: Provider[] }` | 403 |
| `GET /inboxes` | `inboxes.read` | 200 `{ items: Inbox[] }` | 403 |
| `POST /inboxes` | `inboxes.manage` | 201 `Inbox` | 403, 409 `already_connected` · `external_id_in_use` · `inbox_name_taken`, 422 `unknown_provider` · `invalid_member` · `credentials_rejected` · `inbox_limit_reached` · validación, 429, 503 `provider_unavailable` |
| `GET /inboxes/{id}` | `inboxes.read` | 200 `Inbox` | 404 |
| `PATCH /inboxes/{id}` | `inboxes.manage` | 200 `Inbox` | 403, 404, 409 `version_conflict` · `inbox_archived` · `inbox_name_taken`, 422 |
| `GET /inboxes/{id}/members` | `inboxes.read` | 200 `{ items: InboxMember[] }` | 404 |
| `POST /inboxes/{id}/members` | `inboxes.manage` | 200 `{ items: InboxMember[] }` | 403, 404, 409 `inbox_archived`, 422 `invalid_member` |
| `DELETE /inboxes/{id}/members/{user_id}` | `inboxes.manage` | 204 | 403, 404, 409 `inbox_archived` |
| `POST /inboxes/{id}/disconnect` | `inboxes.manage` | 204 | 403, 404 |
| `POST /inboxes/{id}/reconnect` | `inboxes.manage` | 200 `Inbox` | 403, 404, 409 `already_active` · `inbox_archived` · `already_connected` · `external_id_in_use`, 422 `external_id_mismatch` · `credentials_rejected`, 429, 503 |
| `POST /inboxes/{id}/archive` | `inboxes.manage` | 204 | 403, 404 |

Esquemas:
- `Provider`: `key`, `fields: ProviderField[]`. `ProviderField`: `key`, `kind` (`config`\|`secret`), `required`.
- `Inbox`: `id`, `name`, `reply_policy`, `reopen_window_days`, `sender_name_style`, `business_name` (nullable), `version`, `archived` (bool), `member_count`, `my_access` (`admin`\|`member`), `connection: Connection`, `created_at`.
- `Connection`: `provider`, `status`, y **solo para `inboxes.manage`**: `external_id`, `config`, `credentials_set`, `connected_at`, `disconnected_at` (nullable), `webhook_url` (solo en `GET /inboxes/{id}`, en la creación y en la reconexión; nunca en las listas; `null` si está desconectada o no se pudo descifrar).
- `InboxMember`: `user_id`, `display_name`, `email`, `role`, `joined_at`.
- `credentials` y `config` de `POST` y `reconnect`: objetos de strings; el servidor rechaza claves que el proveedor no declara y exige las `required`. Tamaño máximo del cuerpo: 16 KiB.
- Rate limit: política `inboxes.connect` (10 por hora y empresa).

### Eventos
Ninguno de dominio (§2). Contratos de eventos futuros: `ChannelConnected`/`ChannelDisconnected` los añadirá la spec que los consuma.

### Jobs y realtime
Ninguno.

### Configuración
| Variable | Uso | Por defecto |
|---|---|---|
| `SECRETS_ENCRYPTION_KEYS` | Claves de cifrado de credenciales: `id:base64,id:base64`; la **primera** cifra, todas descifran (ADR-0040) | **Obligatoria** en `api`, `worker` y `all` en producción; en desarrollo y test, una clave fija conocida |

### API Go entre módulos (paquete raíz de cada uno, §8)
`integrations`: `Get`, `ResolveWebhook`, `RegisterProvider`. `inboxes`: `Get`, `ByConnection`, `IsMember`, `MemberUserIDs`, `Policy`.

## 8. Datos

Una migración nueva (`migrations/20261212120000_create_inboxes_and_connections.sql`; la 0007 usa una posterior). Plantilla RLS de la 0002 en las tres tablas (`tenant_isolation`, `FORCE ROW LEVEL SECURITY`). Los `id` son UUIDv7 generados en Go (ADR-0018). `omni_app` recibe privilegios por los default privileges de la 0002.

- `channel_connections` (RLS): `id uuid PK`, `tenant_id uuid NOT NULL REFERENCES tenants ON DELETE CASCADE`, `provider text NOT NULL CHECK (provider ~ '^[a-z][a-z0-9_]{1,31}$')`, `external_id text NOT NULL CHECK (char_length(external_id) BETWEEN 1 AND 255)`, `status text NOT NULL CHECK (status IN ('active','disconnected'))`, `config jsonb NOT NULL DEFAULT '{}'`, `credentials_enc bytea NULL`, `webhook_token_enc bytea NULL`, `webhook_token_hash bytea NULL UNIQUE`, `key_id smallint NULL`, `connected_at timestamptz NULL`, `disconnected_at timestamptz NULL`, `created_by uuid NULL REFERENCES users ON DELETE SET NULL`, `created_at`, `updated_at`.
  - `UNIQUE (tenant_id, id)` (destino de claves compuestas, p. ej. de `contact_identities` en la 0007).
  - `CHECK` de coherencia con dos ramas: `status = 'active'` exige `credentials_enc`, `webhook_token_enc`, `webhook_token_hash`, `key_id` y `connected_at` no nulos y `disconnected_at` nulo; `status = 'disconnected'` exige los cuatro primeros **nulos** y `disconnected_at` no nulo (`connected_at` se conserva, para mostrar la última conexión). `key_id` es único para los dos blobs: se cifran en la misma operación con la misma clave y la 0017 los reencripta a la vez.
  - `CREATE UNIQUE INDEX channel_connections_active_account ON channel_connections (provider, external_id) WHERE status = 'active'`.
- `inboxes` (RLS): `id uuid PK`, `tenant_id`, `connection_id uuid NOT NULL UNIQUE`, `name citext NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100)`, `reply_policy text NOT NULL DEFAULT 'open' CHECK (IN ('open','assignee_only'))`, `reopen_window_days smallint NOT NULL DEFAULT 7 CHECK (BETWEEN 0 AND 365)`, `sender_name_style text NOT NULL DEFAULT 'friendly' CHECK (IN ('friendly','professional'))`, `business_name text NULL CHECK (char_length(business_name) <= 100)`, `version integer NOT NULL DEFAULT 1`, `archived_at timestamptz NULL`, `created_by`, `created_at`, `updated_at`.
  - `FOREIGN KEY (tenant_id, connection_id) REFERENCES channel_connections (tenant_id, id)`.
  - `UNIQUE (tenant_id, id)` (destino de `conversations` en la 0011).
  - `CREATE UNIQUE INDEX inboxes_name ON inboxes (tenant_id, name) WHERE archived_at IS NULL`.
- `inbox_members` (RLS): `tenant_id`, `inbox_id`, `user_id`, `created_at`, `PRIMARY KEY (inbox_id, user_id)`.
  - `FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE`.
  - `FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE`.
  - Índice `(tenant_id, user_id)` para «mis bandejas».
- La clave foránea hacia `memberships` cruza módulos **en la base de datos** (la regla de límites es sobre imports de Go): es lo que da la integridad que Chatwoot no tiene (F1, F9). Ninguna otra tabla se toca.
- **Retención:** conexiones y bandejas no se borran (solo con la empresa, Fase 5). Las credenciales se anulan al desconectar.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (tabla/campo @ v4.11.2-1416) | omni | Por qué cambia |
|---|---|---|---|
| Canal del inbox | `inboxes.channel_type` + `channel_id` polimórfico, una tabla `channel_*` por proveedor, sin FK (`schema.rb:1407-1433`) | `channel_connections` con `provider` + `config` + credenciales cifradas; `inboxes.connection_id` con FK compuesta | Integridad y un solo modelo (ADR-0007, F1) |
| Dos inboxes sobre un canal | Posible: índice `(channel_id, channel_type)` no único | `UNIQUE (connection_id)` | Una conexión no alimenta dos bandejas |
| Número o bot único | Único global y para siempre, validado en Rails (`channel/whatsapp.rb:39`, `channel/telegram.rb:27`) | Único entre **activas** de la plataforma, índice parcial; se libera al desconectar; verificación de propiedad antes de activar | Sin carreras ni números secuestrados (decisión de la 0000 §14) |
| Cifrado | Condicional (`encrypts … if Chatwoot.encryption_configured?`, `telegram.rb:21`, `whatsapp.rb:31`) | AES-256-GCM obligatorio, AAD por fila, `key_id` (ADR-0040) | F10 y F12 |
| Token del webhook | 360dialog: aleatorio o derivado de un secreto global (`whatsapp.rb:164-172`) | Aleatorio por conexión, con la empresa dentro, hash para buscar, nuevo al reconectar | Rotable, sin derivar de un secreto global |
| Miembros | `inbox_members` único `(inbox_id, user_id)`, sin `account_id`, efecto en Redis (`inbox_member.rb:25-26`) | `inbox_members` con `tenant_id` y FK compuestas con cascade; sin efectos fuera de PostgreSQL | F9 |
| Visibilidad | Admin ve todo; agente los suyos (`user.rb:164-166`) | Igual el admin; supervisor y agente los suyos; 404 sin acceso | Mismo comportamiento visible |
| Borrado | Real, asíncrono, borra conversaciones y mensajes (`inboxes_controller.rb:82-85`, `delete_object_job.rb`) | Archivar: borrado lógico y síncrono, conserva datos y libera la cuenta | Sin pérdida de historial ni huérfanos; coherente con contactos (0007) |
| Mensajes tras resolver | `allow_messages_after_resolved` booleano, solo en el widget (`widget/messages_controller.rb:49-56`) | `reopen_window_days` 0–365 (por defecto 7), para todos los canales | ADR-0029; In6 |
| Nombre del remitente | `sender_name_type` + `business_name` | `sender_name_style` + `business_name` (solo se guardan) | In7; lo usa el email |
Fuente: [chatwoot-inboxes-connections.md](../../docs/research/chatwoot-inboxes-connections.md) y [chatwoot-data-model.md](../../docs/research/chatwoot-data-model.md).

### Qué ofrece una conexión a otras specs
Contrato estable, para que la 0007 y las siguientes lo referencien sin leer nada más:
- **Tabla `channel_connections`:** `UNIQUE (tenant_id, id)` → destino de claves foráneas compuestas `(tenant_id, connection_id)`. Su `id` **nunca cambia** y la fila **nunca se borra** mientras exista la empresa (desconectar solo cambia `status`). Así `ContactIdentity` (0007, única por `(tenant_id, connection_id, external_id)`) sigue válida al desconectar, reconectar o archivar la bandeja. La 0007 usará `ON DELETE` por defecto (sin cascade) hacia la conexión.
- **Identidad estable:** `provider` y `external_id` son inmutables. `external_id` es el id de la **cuenta** del proveedor, no el del contacto.
- **Go (`integrations`, paquete raíz):** `Get(ctx, id) (Connection, error)` bajo la transacción de empresa del `ctx`, con `Connection{ID, TenantID, Provider, ExternalID, Status}` (sin credenciales ni configuración). `ErrNotFound` si no existe en la empresa del `ctx`. Para saber si una conexión admite mensajes nuevos, mirar `Status == active`.
- **Qué NO hay:** la conexión no sabe de bandejas ni de contactos. La 0007 no referencia bandejas: la identidad cuelga de la conexión (DOMAIN_MODEL §4).
- **Aislamiento (0005):** la 0007 necesita una conexión para sembrar `contact_identities`; la `Seed` de esta spec deja `Company.ConnectionID` y `Company.InboxID`.
- **Para la 0010:** `integrations.ResolveWebhook` (§4). **Para la 0011/0012:** `inboxes.Policy(ctx, inboxID) → {ReplyPolicy, ReopenWindowDays}`. **Para la 0014/0026:** `inboxes.IsMember` y `inboxes.MemberUserIDs`. **Para la 0010:** `inboxes.ByConnection(ctx, connectionID)`.
- **Para canales (ADR-0007):** `integrations.RegisterProvider(Provider)` desde `internal/bootstrap`. `Provider` es una interfaz Go pequeña: `Key()`, `Fields()`, `Normalize(config, credentials) (Account, error)` y `Verify(ctx, Account) error`. El descifrado de credenciales para enviar mensajes lo ofrece `integrations` a los adaptadores cuando la 0010/0012 lo definan; en esta spec nadie fuera de `integrations` descifra.

## 9. UX

Pantallas en `web/apps/dashboard/src/modules/inboxes` (arquitectura hexagonal de ADR-0036; componentes de shadcn/ui, i18n es/en desde el primer día, ADR-0038). Aparecen en el shell de la 0006 bajo **Ajustes → Bandejas**, solo para quien tenga acceso.
- **Lista:** nombre, canal, estado de la conexión (`Activa`/`Desconectada`), nº de miembros. Estado **vacío**: «Aún no tienes bandejas» con el botón «Crear bandeja» (admin); sin proveedores registrados: «Todavía no hay canales disponibles». Cargando: esqueleto. Error: reintento. Supervisor/agente ven solo las suyas, en modo lectura.
- **Crear (diálogo en pasos):** 1) elegir canal (de `GET /providers`); 2) campos del canal (generados desde `fields`; los `secret` como contraseña, sin mostrar al volver atrás); 3) nombre, política de respuesta y ventana de reapertura (con explicación en lenguaje claro: «0 = una conversación nueva cada vez»); 4) miembros. Mensajes: credenciales rechazadas junto al formulario; proveedor caído con botón «Reintentar» y lo escrito conservado; cuenta en uso: «Esta cuenta ya está conectada en omni» (la misma empresa: enlace a la bandeja).
- **Detalle (pestañas):** *General* (ajustes, con aviso «alguien cambió esto, recarga» en 409), *Miembros* (buscar y añadir; quitar con un clic; aviso si no hay ninguno) y *Conexión* (cuenta, estado, `credentials_set` como «Credenciales guardadas», URL del webhook con botón de copiar, desconectar, reconectar, archivar). Desconectar y archivar piden confirmación explicando qué se conserva y que la cuenta queda libre.
- **Atajos y accesibilidad:** `Esc` cierra diálogos; foco gestionado por los componentes de shadcn; todo accionable con teclado; sin atajos globales nuevos (principio UX «los atajos son de la bandeja», [UX_PRINCIPLES](../../docs/design/UX_PRINCIPLES.md)).
- Los textos de campos de cada proveedor van en i18n por clave (`providers.<provider>.fields.<campo>`); un proveedor sin traducción muestra la clave y falla un test de i18n.

## 10. Observabilidad y auditoría
- **Logs de seguridad** (`slog`, nivel info, como `security_log.go` de la 0004) con `tenant_id`, `actor_user_id`, `inbox_id`, `connection_id` y `provider`: `inbox.created`, `inbox.settings_changed` (solo los nombres de los campos), `connection.disconnected`, `connection.reconnected`, `inbox.archived`, `inbox.member_added`/`removed`, `connection.account_conflict` (sin la cuenta ni la empresa dueña). **Nunca** `config`, credenciales, token, ni el id externo. La ruta `/webhooks/{provider}/{token}` lleva un secreto portador: el log de acceso, las trazas (`http.target`) y las métricas por ruta usan la **plantilla** de la ruta y nunca el token real (test en la tarea del HTTP; el endpoint llega en la 0010).
- **Métricas:** `omni_connection_changes_total{provider,action,result}` (`created|reconnected|disconnected|archived` × `ok|conflict|rejected|unavailable`) y `omni_provider_verify_seconds{provider,result}` (histograma). Etiquetas de cardinalidad baja.
- **Trazas:** span `integrations.verify` por llamada de verificación; sin atributos con datos de la cuenta.
- Auditoría consultable: Fase 5 ([0000 §10](../0000-mvp-scope/spec.md#10-observabilidad-y-auditoría)); en el MVP bastan estos logs.

## 11. Tests
- **Unitarios (dominio y casos de uso con fakes):** validación de ajustes y nombre; `Normalize` por el proveedor falso; máquina `active`↔`disconnected`; token de webhook (formato, hash, empresa dentro); `secrets` (AES-GCM: round trip, AAD distinta falla, clave desconocida, clave rotada, manipulación detectada, nonce distinto en cada cifrado).
- **Integración (Testcontainers):** repositorios y CHECK de la migración (incluida una desconectada con credenciales rellenas, que debe fallar); un test que captura el `slog` durante crear, reconectar y un `Verify` fallido y comprueba que ni credenciales ni token ni id externo aparecen; errores de validación sin valores de campos secretos; clave desconocida al abrir el detalle; `inbox_members` con cascade al quitar la membresía (también con `FORCE RLS`); registro de proveedores y orden de las llamadas de red respecto a la transacción (el fake de `Verify` comprueba que `tx.From(ctx)` falla); credenciales en la BD no contienen el texto en claro; respuesta de `GET` sin secretos.
- **Concurrencia** (`/concurrency-test`): N goroutines de **dos empresas** conectando la misma cuenta → exactamente una conexión activa y N−1 conflictos; doble envío de la misma empresa; 150 creaciones simultáneas con límite 100; desconectar vs reconectar; reconectar contra otra empresa que toma la cuenta; añadir miembro vs quitar de la empresa; dos `PATCH` con la misma `version`; archivar vs crear con el mismo nombre.
- **Aislamiento de tenant (suite de la 0005, `tests/isolation/inboxes.go` e `integrations.go`):**
  - Operaciones declaradas (clase `Tenant`): `listProviders`, `listInboxes`, `createInbox`, `getInbox`, `updateInbox`, `listInboxMembers`, `addInboxMembers`, `removeInboxMember`, `disconnectInbox`, `reconnectInbox`, `archiveInbox`.
  - Tablas con `Seed`: `channel_connections`, `inboxes`, `inbox_members`; la `Company` gana `ConnectionID` e `InboxID` (los usará la 0007).
  - Jobs: ninguno.
  - Casos de `MULTITENANCY_SECURITY.md` §9 que se añaden: A no puede leer, editar, desconectar ni archivar una bandeja de B por UUID (404); A no puede añadir como miembro a una persona de B (422 `invalid_member`); una bandeja de A no puede apuntar a una conexión de B (FK compuesta, a nivel de BD); `ResolveWebhook` con el token de B y el id de empresa cambiado a A → `ErrNotFound`; el 409 `external_id_in_use` es idéntico exista o no la cuenta en otra empresa y no incluye ningún id; el índice único de cuenta activa ve filas de otras empresas bajo RLS; las credenciales de A copiadas a una fila de B no se pueden descifrar (AAD).
- **E2E (Playwright, proveedor falso registrado en el entorno de test):** crear una bandeja, añadir un miembro, entrar como ese agente y verla; cambiar ajustes; desconectar y reconectar; archivar; ver el error de cuenta en uso; cambiar el idioma de la pantalla.

## 12. Criterios de aceptación
- [x] Dadas dos empresas que conectan **a la vez** la misma cuenta del proveedor (50 intentos en paralelo por empresa), entonces hay exactamente una conexión activa y todos los demás reciben 409; la respuesta no revela de quién es la cuenta.
- [x] Dado un doble envío del formulario de crear, entonces hay una sola bandeja.
- [x] Dada una conexión desconectada, cuando otra empresa conecta su cuenta y la primera intenta reconectar, entonces recibe 409 y no se pierde nada.
- [x] Dado un admin que crea una bandeja con credenciales válidas, entonces en la base de datos las credenciales y el token no aparecen en claro, la API no las devuelve y los logs no las contienen.
- [x] Dado un proveedor que rechaza las credenciales o está caído, entonces no se crea ninguna fila y la verificación no ocurre dentro de una transacción.
- [x] Dada una `SECRETS_ENCRYPTION_KEYS` ausente en producción, entonces el proceso `api` no arranca con un mensaje claro.
- [x] Dado un agente que no es miembro de una bandeja, entonces `GET /inboxes/{id}` responde 404 y no aparece en su lista; el admin la ve y la gestiona.
- [x] Dada una persona quitada de la empresa (0004), entonces desaparece de todas las bandejas en la misma operación.
- [x] Dada una conexión desconectada o archivada, entonces `ResolveWebhook` con su token antiguo devuelve `ErrNotFound`.
- [x] Dada una bandeja archivada, entonces conserva sus datos, libera la cuenta y el nombre, y no admite cambios.
- [x] Dado un `PATCH` con una `version` vieja, entonces 409 `version_conflict` y nada cambia.
- [x] Dada una empresa con 100 bandejas, entonces la 101 se rechaza con 422 `inbox_limit_reached`, también con creaciones simultáneas.
- [x] La suite de aislamiento (0005) cubre todas las operaciones y tablas nuevas y `make check` y `make test-int` pasan.
- [x] La interfaz de Ajustes → Bandejas funciona en español e inglés.

Dónde se prueba cada criterio (en orden):
1. `TestConcurrent_TwoCompaniesConnectTheSameAccount` (`internal/modules/inboxes/concurrency_integration_test.go`) y `TestExternalIDInUseSaysNothing` (`tests/isolation`).
2. `TestConcurrent_DoubleSubmitMakesOneInbox`.
3. `TestConcurrent_ReconnectVsAnotherCompanyTakingTheAccount` y `TestReconnect_LosingTheAccountLeavesTheInboxDisconnected`.
4. `TestInboxes_HTTP` (`internal/bootstrap`: nada en claro en respuestas ni logs), `TestSealedDataDoesNotMove`, la prueba de esquema de `integrations` y E2E «sin secretos visibles».
5. `TestCreate_ProviderRejectionStoresNothing`, el fake de `Verify` que falla con una transacción abierta y `TestInboxes_HTTP` (422 y 503).
6. `TestRun_ProductionNeedsTheEncryptionKeys` de `cmd/omni/main_test.go` y `internal/platform/config/encryption_test.go`.
7. `TestVisibilityByRole`, `TestInboxesAcrossCompanies` y el E2E del agente.
8. `TestConcurrent_AddMemberVsLeavingTheCompany` y el cascade de `schema_integration_test.go`.
9. `TestResolveWebhookWithAnotherCompany` y las pruebas de `ResolveWebhook` en `integrations`.
10. `TestArchive_FreesTheAccountAndTheName`, `TestConcurrent_ReconnectVsArchive…`, `TestConcurrent_ArchiveVsCreateWithTheSameName`.
11. `TestConcurrent_TwoPatchesWithTheSameVersion` y `TestUpdate_VersionNameAndArchive`.
12. `TestConcurrent_TheInboxLimitHolds`.
13. `tests/isolation` (`TestDeclarations_EverythingIsDeclared`, `TestTenantOperations`, `TestTenantTables`) con `make check` y `make test-int`.
14. `web/apps/dashboard/e2e/inboxes.spec.ts` (es y en), `inboxes-pages.test.tsx`, `create-inbox-page.test.tsx` y la paridad de `locales.test.ts`.

## 13. Rollout
- Migración nueva y aditiva; sin feature flag. En **producción** no hay proveedores registrados y la funcionalidad no ofrece canales hasta la 0009; fuera de producción (`development`, `test`) se registra el proveedor falso `dev_fake` para desarrollo, pruebas y E2E (plan §6). Los canales reales llegan detrás de su variable de entorno (0000 §13).
- `SECRETS_ENCRYPTION_KEYS` es nueva y obligatoria en producción: se documenta en `.env.example`, en `docs/guides/LOCAL_SETUP.md` y en la guía de la 0034 (`omni config check`). Una instalación existente debe definirla antes de actualizar.
- Actualizar en el mismo PR de implementación: `docs/DOMAIN_MODEL.md`, `docs/MULTITENANCY_SECURITY.md` §6 (cifrado concreto) y la tabla de casos adversarios de §9.

## 14. Clarificaciones
Decisiones del interrogatorio (Diego, 2026-12-11, «sí a todo» a las 14 recomendaciones):
- P: ¿Cómo se crea una bandeja? → R: **De una vez**: `POST /inboxes` verifica con el proveedor (fuera de la transacción) y crea conexión y bandeja juntas. Dos módulos: `integrations` e `inboxes`; la bandeja apunta a la conexión.
- P: ¿Cifrado? → R: **ADR-0040**: AES-256-GCM en la aplicación, claves en `SECRETS_ENCRYPTION_KEYS` con id (rotables), obligatoria en producción; solo `integrations` descifra; la API nunca devuelve secretos. Rotación completa → 0017.
- P: ¿Unicidad de la cuenta? → R: **Única entre conexiones activas de toda la plataforma** (índice parcial); conflicto con otra empresa = 409 genérico; el proveedor verifica propiedad antes de activar; desconectar libera.
- P: ¿Estados? → R: Solo `active` y `disconnected`. Reconectar reutiliza la fila con el **mismo id externo**; la salud es la 0017.
- P: ¿Proveedores en esta spec? → R: **Registro vacío en producción hasta la 0009**; `GET /providers` y pantalla generada desde los campos; pruebas con un proveedor falso.
- P: ¿Quién ve y gestiona? → R: Admin ve todas y gestiona todo; supervisor y agente solo las suyas; sin acceso = 404; solo cuentan para asignación los miembros explícitos.
- P: ¿Miembros? → R: Cualquier miembro de la empresa; añadir y quitar idempotentes (no «reemplazar todo»); cascade al salir de la empresa; bandeja sin miembros permitida.
- P: ¿Ajustes? → R: Columnas de `inboxes`: nombre único entre no archivadas, `reply_policy`, `reopen_window_days` (0–365, 7 por defecto, 0 = nunca reabre; cubre In6), `sender_name_style` y `business_name`; `version` para concurrencia.
- P: ¿Borrar? → R: **Archivar** (borrado lógico): desconecta, libera cuenta y nombre, conserva datos; sin desarchivar ni borrado real.
- P: ¿Webhook? → R: Token aleatorio con la empresa dentro, hash para buscar y cifrado para volver a mostrar; cambia al reconectar; `ResolveWebhook` para la 0010.
- P: ¿Qué queda fuera? → R: lista de §2 «No objetivos».
- P: ¿Pantallas? → R: Sí, sencillas, es/en, con shadcn.
- P: ¿Rate limit? → R: 10 por hora y empresa al crear y reconectar; 503 `provider_unavailable` y 422 `credentials_rejected`.
- P: ¿Límite con la 0007? → R: §8 «Qué ofrece una conexión a otras specs»; términos nuevos en el glosario y ajuste de `DOMAIN_MODEL.md`.
- `/clarify` (Diego, 2026-12-11, «sí» a las 3): máximo 100 bandejas no archivadas por empresa; reconectar cambia el token del webhook; quien crea la bandeja no queda como miembro automáticamente (el admin puede añadirse con un clic). Además `POST …/members` admite como máximo 100 ids y `reconnect` no lleva `version` (la guarda es el estado de la conexión).

## 15. Preguntas abiertas
Ninguna que bloquee la implementación. Quedan para sus specs: qué verifica cada proveedor al conectar (0018, 0019, 0021, 0022); filtro SSRF para proveedores con hosts escritos por el usuario (0022); cuándo y cómo se rota la clave de cifrado (0017).
