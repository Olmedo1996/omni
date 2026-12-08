# 0004 · Empresas, miembros, roles e invitaciones

**Estado:** Implemented (2026-12-07) · **Módulo dueño:** tenancy (backend `internal/modules/tenancy`, frontend `web/apps/dashboard/src/modules/tenancy`) · **Fecha:** 2026-12-07

> Tercera spec de la Fase 1 en el backlog de la [spec 0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs). Depende de la [0002](../0002-platform-foundation/spec.md) (`tx.WithTenant`, RLS, jobs, rate limit) y de la [0003](../0003-identity-local-auth/spec.md) (usuarios, sesiones, correo). Cubre T1–T4 y T9 de [chatwoot-features.md](../../docs/research/chatwoot-features.md) y el journey D1 de [JOURNEYS.md](../../docs/JOURNEYS.md). Investigación: [chatwoot-tenancy-memberships.md](../../docs/research/chatwoot-tenancy-memberships.md).

## 1. Problema

Tras la 0003 una persona puede iniciar sesión, pero no pertenece a ninguna **empresa** (tenant) y no hay forma de crear una, invitar al equipo ni saber en qué empresa trabaja cada petición. La plataforma (0002) ya sabe fijar la empresa en una transacción con RLS, pero nadie la pone en el `ctx`: ninguna spec de negocio (contactos, inboxes, conversaciones) puede empezar sin esto.

En Chatwoot ([investigación](../../docs/research/chatwoot-tenancy-memberships.md) §4):
- Solo la pantalla impide quitar o degradar al **último administrador**; el backend no lo comprueba y dos cambios a la vez dejan la cuenta sin admin.
- No hay invitación como entidad: invitar a alguien que ya tiene cuenta lo mete en la empresa **sin preguntarle**; al nuevo le llega un enlace de restablecer contraseña.
- La cuenta va en la URL con ids secuenciales y las respuestas distinguen "no existe" de "no eres miembro": se pueden enumerar cuentas.
- Quitar a alguien de su última cuenta **borra a la persona** y sus mensajes pierden el autor (issues #16354, #16116).
- El alta del primer admin depende de una bandera en Redis, no es atómica y dos peticiones a la vez pueden crear dos super admins.

## 2. Objetivos / No objetivos

### Objetivos
- Crear una empresa; quien la crea queda como su admin.
- Membresías con rol fijo `admin`, `supervisor` o `agent`; permisos por rol en una lista del código.
- **Empresa activa** guardada en la sesión, con selector para cambiarla y comprobación de la membresía en cada petición; el middleware pone la empresa y el rol en el `ctx` para todas las specs siguientes.
- Invitaciones por email con rol: 7 días, un solo uso, reenviar y revocar, aceptación obligatoria; quien no tiene cuenta la crea desde la invitación.
- Gestión de miembros: ver, cambiar rol, quitar, salir. Una empresa nunca se queda sin admin.
- Ajustes generales: nombre, idioma por defecto y zona horaria, con concurrencia optimista.
- Primer administrador de una instalación propia: pantalla `/setup` con código de instalación; comando `omni tenant create` para más empresas.
- En desarrollo, `dev@omni.local` es admin de una empresa de prueba.
- Pantallas sencillas en el dashboard para todo lo anterior.

### No objetivos (van en la spec indicada)
- Suspender, borrar o exportar una empresa; panel del administrador de plataforma → Fase 5 (T10).
- Roles personalizados → Fase 5 (T6). Esta spec deja los permisos listos para ampliarse sin migrar roles.
- Tokens de API e integraciones → spec que los necesite.
- Equipos, inboxes y sus miembros → 0008 (inboxes) y spec de equipos.
- Qué pasa con las conversaciones de un miembro que se va → spec de conversaciones/asignación (0012); aquí no existen todavía.
- Email de soporte y dominio de correo de la empresa → spec del canal de email.
- Métodos de login por empresa y forzar SSO → 0020.
- Shell de 3 columnas, `packages/ui`, i18n de la interfaz → 0006. Aquí las pantallas son sencillas y en español fijo.
- Suite de aislamiento completa → 0005 (aquí cada endpoint trae su test A/B).
- Eventos de dominio (`TenantCreated`, `MemberInvited`): ningún módulo los consume todavía; los logs de seguridad cubren la trazabilidad (§10).

## 3. Actores, tenant y permisos

- **Persona autenticada sin empresa:** ve "crea tu empresa" (si está permitido, §5) o "espera una invitación"; acepta invitaciones dirigidas a su email.
- **Miembro** de una empresa, según su rol:

| Permiso (código) | admin | supervisor | agent |
|---|---|---|---|
| `tenant.read` · ver nombre y ajustes | ✓ | ✓ | ✓ |
| `members.read` · ver miembros (nombre, email, rol) | ✓ | ✓ | ✓ |
| `tenant.update` · editar ajustes generales | ✓ | — | — |
| `members.manage` · cambiar rol, quitar miembros | ✓ | — | — |
| `invitations.manage` · invitar, ver pendientes, reenviar, revocar | ✓ | — | — |
| salir de la empresa | ✓ (si no es el último admin) | ✓ | ✓ |

  Specs posteriores añaden permisos a esta lista (p. ej. `conversations.reassign` para supervisor). Sin permiso → 403 `forbidden`.
- **Visitante anónimo con enlace de invitación:** ve a qué empresa le invitan y crea su cuenta desde ahí.
- **Operador de la instalación:** lee el código de instalación en el log, usa `/setup` y `omni tenant create`.
- **Worker:** envía los correos de invitación.
- **Empresa:** sale **siempre** de la sesión validada (empresa activa + membresía comprobada en cada petición). La única entrada de un id de empresa desde el navegador es `POST /me/active-tenant`, que solo se acepta si la persona es miembro (selección validada, `MULTITENANCY_SECURITY.md` §2). El enlace de invitación lleva el id de la empresa **dentro del token**: solo sirve para buscar el token en esa empresa; sin el secreto correcto no da acceso a nada (§5).

## 4. Flujos

### Crear empresa (SaaS)
1. La persona autenticada (email confirmado) envía nombre, idioma y zona horaria (`POST /api/v1/tenants`; por defecto su idioma y zona horaria del perfil).
2. Si la creación no está permitida (§5) → 403 `tenant_creation_disabled`. Rate limit 5 al día por persona → 429.
3. En una transacción con la empresa nueva (`tx.WithTenant` con el id recién generado): `INSERT` en `tenants` y membresía `admin` de la persona.
4. Se fija como empresa activa de la sesión actual → 201 con la empresa y el rol.

### Empresa activa
1. Tras el login la sesión no tiene empresa activa. El dashboard pide `GET /api/v1/me/tenants` (empresas de la persona con su rol y `last_used_at`, y cuál es la activa).
2. Sin empresas → pantalla "crea tu empresa" o "espera una invitación". Con una o más → el dashboard elige la de `last_used_at` más reciente y llama a `POST /api/v1/me/active-tenant {tenant_id}`.
3. El servidor comprueba la membresía. No es miembro o la empresa no existe → 404 `not_found` (mismo cuerpo en los dos casos). Es miembro → guarda la empresa en la sesión, actualiza `memberships.last_used_at` → 200 con la empresa y el rol.
4. Cambiar de empresa en el selector repite el paso 3; el dashboard vacía su caché de datos.

### Petición con empresa (todas las rutas bajo `/api/v1/tenant/…` y las de specs posteriores)
1. El middleware de sesión (0003) da el usuario, la sesión y su empresa activa.
2. El middleware de empresa, dentro de una transacción con esa empresa, lee la membresía `(tenant_id, user_id)`.
3. Hay membresía → pone la empresa (`tenancy.WithTenantID`) y el rol en el `ctx`. Un cambio de rol o una baja se notan en la siguiente petición.
4. No hay empresa activa, o ya no es miembro → 403 `no_active_tenant`; si ya no es miembro, además se borra la empresa activa de la sesión. El dashboard lleva al selector.
5. Pestaña que se quedó en otra empresa: el dashboard manda en cada petición la cabecera `X-Omni-Tenant` con la empresa que cree activa (la última que le dio el servidor). Si no coincide con la empresa activa de la sesión (otra pestaña cambió de empresa) → 409 `active_tenant_changed` y no se cambia nada; el dashboard olvida lo que tenía en caché y vuelve a cargar la empresa activa. La cabecera solo se compara, nunca elige la empresa; sin ella no hay comprobación (scripts, CLI). Listar y cambiar de empresa no la miran. Malformada → 400.

### Invitar
1. Un admin envía email y rol (`POST /api/v1/tenant/invitations`). Rate limit 50 por hora y empresa.
2. Validaciones: email con formato válido; ya es miembro → 409 `already_member`; ya hay una invitación pendiente sin caducar → 409 `invitation_pending` (la pantalla ofrece reenviar).
3. En la transacción de la empresa: si había una invitación caducada para ese email, se marca revocada; se crea la nueva (`expires_at` = ahora + 7 días) y se encola `tenancy.send_invitation` con `InsertTx` → 201.
4. **Worker:** en una transacción de la empresa genera el token (§5), guarda solo su hash en la invitación (el anterior deja de valer) y hace commit; fuera de la transacción envía el correo en el idioma de la empresa. Si la invitación ya no está pendiente, termina sin enviar. Reintentos de SMTP: como la 0003 (solo vale el último enlace enviado).

### Reenviar y revocar
- `POST /api/v1/tenant/invitations/{id}/resend` → solo pendientes (aunque hayan caducado): nueva caducidad a 7 días desde ahora y se encola el envío → 202. El enlace anterior deja de valer cuando se envía el nuevo. Aceptada o revocada → 409 `invitation_not_pending`.
- `DELETE /api/v1/tenant/invitations/{id}` → marca revocada → 204. Repetir → 204. Aceptada → 409 `invitation_not_pending`.

### Aceptar una invitación
La página `/invite?token=…` guarda el token en memoria de la pestaña, lo quita de la URL y pide `POST /api/v1/invitations/preview {token}` → nombre de la empresa, nombre de quien invita, email invitado, rol y `account_state`: `none` (no hay cuenta con ese email), `unverified` o `verified`. Token inválido, usado, revocado o caducado → 400 `invalid_token`.
- **Con sesión y el mismo email (cuenta confirmada)** → `POST /api/v1/invitations/accept {token}`. En la transacción de la empresa: marca la invitación aceptada (`… WHERE accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()`), crea la membresía con el rol (si ya era miembro, se deja la existente) y fija la empresa activa → 200. Email distinto → 403 `invitation_email_mismatch` (la página ofrece cerrar sesión).
- **Sin sesión, cuenta `verified`** → la página pide iniciar sesión y vuelve a `/invite` con el token (guardado en `sessionStorage`, nunca en la URL de redirección).
- **Sin sesión, cuenta `none` o `unverified`** → la persona escribe nombre y contraseña → `POST /api/v1/invitations/accept-new {token, display_name, password}`. En **una** transacción de la empresa: consume la invitación, crea el usuario confirmado con su identidad `local` (o, si existía sin confirmar, le pone esta contraseña, lo confirma y revoca sus sesiones, igual que el "termina tu registro" de la 0003) y crea la membresía → 204. La página lleva al login con el email puesto. Funciona aunque `SIGNUP_ENABLED=false`. Si existe y está confirmada → 409 `account_exists` (debe iniciar sesión).
  - *Cambiado por la [spec 0006](../0006-web-shell-i18n/spec.md) §7:* la cuenta nueva usa el primer idioma `es`/`en` de `Accept-Language` y, si no pide ninguno, el de la empresa. La zona horaria sigue siendo la de la empresa; una cuenta reclamada conserva su idioma.
- Al primer login después, el selector elige esta empresa (es la única o la más reciente).

### Miembros
- `GET /api/v1/tenant/members` → todos los miembros: id de usuario, nombre, email, rol, alta.
- `PATCH /api/v1/tenant/members/{user_id} {role}` (admin) → cambia el rol → 200. Si deja la empresa sin admin → 409 `last_admin`.
- `DELETE /api/v1/tenant/members/{user_id}` (admin) → borra la membresía → 204. Si es el último admin → 409 `last_admin`. No existe → 404. La persona no se borra nunca.
- `POST /api/v1/tenant/leave` (cualquier rol) → borra la propia membresía y la empresa activa de la sesión → 204. Último admin → 409 `last_admin`.
- `GET /api/v1/tenant/invitations` (admin) → pendientes y caducadas no revocadas: email, rol, quién invitó, envío, caducidad, estado.

### Ajustes generales
- `GET /api/v1/tenant` → id, nombre, idioma, zona horaria, `version`, y el rol de quien pregunta.
- `PATCH /api/v1/tenant {name?, default_locale?, time_zone?, version}` (admin) → `UPDATE … WHERE id = $1 AND version = $v` con `version = version + 1` → 200. Si `version` no coincide → 409 `version_conflict` (la pantalla avisa "alguien cambió esto, recarga").

### Primer administrador de una instalación propia (`/setup`)
1. Al arrancar `api` o `all`, si la instalación no está configurada (§5), el proceso escribe en el log (nivel warn) el **código de instalación** y la URL `APP_PUBLIC_URL/setup`.
2. `GET /api/v1/setup` → `{available: bool}` (sin datos de nada más). La pantalla `/setup` solo muestra el formulario si `available`.
3. `POST /api/v1/setup {code, email, display_name, password, tenant_name, time_zone}`. Rate limit 10 cada 15 min por IP. Código incorrecto → 403 `invalid_setup_code`. Instalación ya configurada → 409 `setup_done`. Contraseña o email inválidos → 422 (reglas de la 0003).
4. En una sola transacción de la empresa nueva: marca la instalación configurada (`UPDATE … WHERE setup_completed_at IS NULL`; si no afecta filas → 409 `setup_done`), crea el usuario confirmado (o, si el email ya existe, falla con 409 `account_exists`), crea la empresa y la membresía `admin` → 201. La página lleva al login.
5. Si dos personas lo envían a la vez, solo una lo consigue; la otra recibe 409 `setup_done`.

### Comando `omni tenant create`
`omni tenant create --name "<nombre>" --admin-email <email> [--locale es] [--time-zone UTC]`: crea la empresa y hace admin a un usuario **que ya existe**; si no existe, falla con un mensaje claro (el operador puede invitar después). Marca la instalación configurada. Sirve en SaaS y en instalación propia.

### Desarrollo
Con `APP_ENV=development`, el arranque asegura la empresa "Empresa demo" con `dev@omni.local` como admin (idempotente).

### Alternativos y de fallo
- SMTP caído: la invitación queda creada (201) y el job reintenta como en la 0003; la lista muestra "enviando".
- Valkey caído: los rate limits dejan pasar con warning (como la 0002).
- PostgreSQL caído: 503.
- La persona quitada tiene el dashboard abierto: su siguiente petición recibe 403 `no_active_tenant` y la lleva al selector.
- Invitación aceptada en dos pestañas a la vez: una gana; la otra recibe 400 `invalid_token`.

## 5. Reglas de negocio e invariantes

- **Membresía única** por `(tenant_id, user_id)`.
- **Siempre al menos un admin.** Toda operación que quita o degrada a un admin (cambiar rol, quitar, salir) bloquea primero la fila de la empresa (`SELECT … FROM tenants WHERE id = $1 FOR UPDATE`), cuenta los admins y falla con `last_admin` si quedaría cero. Así dos operaciones simultáneas se ejecutan en serie.
- **Un admin puede degradarse o salir** si queda otro admin. Puede quitar a otro admin.
- **Crear empresas:** permitido si `TENANT_CREATION_ENABLED=true` (por defecto igual a `SIGNUP_ENABLED`), exige email confirmado y como máximo 5 al día por persona. Sin límite total por persona.
- **Nombre de empresa:** 1–100 caracteres tras recortar, sin caracteres de control; no es único. Idioma `es`|`en`; zona horaria IANA válida (misma validación que la 0003).
- **Invitación:**
  - Estados: `pending` (sin aceptar ni revocar y sin caducar), `expired` (sin aceptar ni revocar pero `expires_at` pasado), `accepted`, `revoked`.
  - Como máximo **una no aceptada ni revocada** por `(tenant_id, email)` (índice único parcial). Una caducada se revoca al invitar de nuevo.
  - Caduca 7 días después del último envío pedido (invitar o reenviar). Un solo uso.
  - El email se compara sin mayúsculas (`citext`).
  - Rol `admin`, `supervisor` o `agent`. Solo un admin invita.
- **Token de invitación:** `base64url(tenant_id 16 bytes ‖ 32 bytes aleatorios)`. En la BD solo el SHA-256 del token completo. Para buscarlo, el servidor lee el id de empresa del token, abre `tx.WithTenant` con él y busca el hash; un id de empresa inventado no encuentra nada (`invalid_token`). Los jobs nunca llevan el token.
- **Aceptar:** el email de quien acepta debe ser igual al invitado. Aceptar con una cuenta nueva o sin confirmar confirma el email (el enlace llegó a ese buzón).
- **Quitar o salir** borra solo la membresía (y vacía `active_tenant_id` en sus sesiones con esa empresa). `users` nunca se borra por esto.
- **Empresa activa:** `sessions.active_tenant_id`. Solo la fijan `POST /me/active-tenant`, crear empresa y aceptar una invitación con sesión; siempre tras comprobar la membresía. `/setup` y `accept-new` no crean sesión (llevan al login). Cerrar sesión la descarta con la sesión.
- **Código de instalación:** `HMAC-SHA256(AUTH_SECRET, "omni-setup-v1")` en base32, primeros 20 caracteres, mostrados en grupos de 4. Todos los procesos calculan el mismo sin guardarlo. Se compara en tiempo constante. Solo vale mientras `installation.setup_completed_at IS NULL`.
- **Instalación configurada:** `setup_completed_at` se fija con `/setup`, con `omni tenant create` o al crear la primera empresa por cualquier vía (incluida la de desarrollo). Así el SaaS nunca deja `/setup` abierto después de la primera empresa.
- **Errores:** no se distingue "no existe" de "no eres miembro" (404 `not_found`) en ninguna ruta que reciba un id de empresa.

## 6. Concurrencia e idempotencia

| Operación concurrente | Qué garantiza | Mecanismo |
|---|---|---|
| Dos admins degradan o quitan a los dos únicos admins a la vez | Queda al menos uno; el segundo recibe 409 `last_admin` | `SELECT … FROM tenants … FOR UPDATE` y recuento en la misma transacción |
| El último admin sale mientras otro admin lo degrada | Igual | Mismo bloqueo |
| Dos invitaciones al mismo email a la vez | Una sola invitación abierta; la otra 409 `invitation_pending` | Índice único parcial `(tenant_id, email) WHERE accepted_at IS NULL AND revoked_at IS NULL` |
| Aceptar la misma invitación dos veces (doble clic, dos pestañas) | Una membresía; la segunda `invalid_token` | `UPDATE … SET accepted_at = now() WHERE … accepted_at IS NULL … RETURNING` |
| Aceptar mientras un admin revoca | Gana quien llegue primero; nunca aceptada y revocada a la vez | Ambas condiciones en el `WHERE` de cada `UPDATE` |
| Dos `accept-new` con el mismo token y emails nuevos | Un usuario y una membresía | Consumo del token + `UNIQUE (email)` en `users` en la misma transacción |
| Dos `/setup` a la vez | Una instalación configurada, una empresa | `UPDATE installation … WHERE setup_completed_at IS NULL RETURNING` en la transacción |
| Dos admins guardan ajustes a la vez | Ninguno pisa al otro; el segundo 409 `version_conflict` | `version` en el `WHERE` |
| Membresía nueva para alguien que ya es miembro (aceptar tras una invitación antigua) | Una membresía; se mantiene el rol existente | `INSERT … ON CONFLICT (tenant_id, user_id) DO NOTHING` |
| Reintento del job de invitación | Solo el último enlace enviado vale | Cada intento reemplaza el hash |
| Reenviar con un envío todavía pendiente | Sale un solo correo; el enlace anterior deja de valer cuando se guarda el nuevo (al enviarse), no al pulsar "reenviar" | Job único + el worker reemplaza el hash |
| Reenviar varias veces seguidas | Como mucho un job pendiente por invitación | Job único de River por `(kind, tenant_id, invitation_id)` + rate limit |
| Quitar a alguien mientras hace una petición | La petición en curso termina; la siguiente recibe 403 | Membresía leída por petición |

Jobs encolados con `jobs.InsertTx` dentro de la transacción del cambio. Nada de SMTP dentro de una transacción.

## 7. Contratos

### API (OpenAPI, `contracts/openapi/paths/tenancy.yaml`)
Todas bajo `/api/v1`, problem+json con `code` (0002). Escrituras con CSRF (0003). `Cache-Control: no-store` en todas. Las rutas "sesión + empresa" responden además 409 `active_tenant_changed` cuando `X-Omni-Tenant` nombra otra empresa (§4).

| Método y ruta | Auth | Permiso | Éxito | Errores |
|---|---|---|---|---|
| `POST /tenants` | sesión | email confirmado | 201 `ActiveTenant` | 403 `tenant_creation_disabled`, 403 `email_not_verified`, 422, 429 |
| `GET /me/tenants` | sesión | — | 200 `{ items: TenantMembership[], active_tenant_id }` | 401 |
| `POST /me/active-tenant` | sesión | miembro | 200 `ActiveTenant` | 404 `not_found` |
| `GET /tenant` | sesión + empresa | `tenant.read` | 200 `Tenant` | 403 `no_active_tenant` |
| `PATCH /tenant` | sesión + empresa | `tenant.update` | 200 `Tenant` | 403 `forbidden`, 409 `version_conflict`, 422 |
| `GET /tenant/members` | sesión + empresa | `members.read` | 200 `{ items: Member[] }` | 403 |
| `PATCH /tenant/members/{user_id}` | sesión + empresa | `members.manage` | 200 `Member` | 403, 404, 409 `last_admin`, 422 |
| `DELETE /tenant/members/{user_id}` | sesión + empresa | `members.manage` | 204 | 403, 404, 409 `last_admin` |
| `POST /tenant/leave` | sesión + empresa | — | 204 | 409 `last_admin` |
| `GET /tenant/invitations` | sesión + empresa | `invitations.manage` | 200 `{ items: Invitation[] }` | 403 |
| `POST /tenant/invitations` | sesión + empresa | `invitations.manage` | 201 `Invitation` | 403, 409 `already_member`, 409 `invitation_pending`, 422, 429 |
| `POST /tenant/invitations/{id}/resend` | sesión + empresa | `invitations.manage` | 202 | 403, 404, 409 `invitation_not_pending`, 429 |
| `DELETE /tenant/invitations/{id}` | sesión + empresa | `invitations.manage` | 204 | 403, 404, 409 `invitation_not_pending` |
| `POST /invitations/preview` | — | token | 200 `InvitationPreview` | 400 `invalid_token`, 429 |
| `POST /invitations/accept` | sesión | token | 200 `ActiveTenant` | 400 `invalid_token`, 403 `invitation_email_mismatch`, 429 |
| `POST /invitations/accept-new` | — | token | 204 | 400 `invalid_token`, 409 `account_exists`, 422, 429 |
| `GET /setup` | — | — | 200 `{ available }` | — |
| `POST /setup` | — | código | 201 | 403 `invalid_setup_code`, 409 `setup_done`, 409 `account_exists`, 422, 429 |

Esquemas:
- `Role`: `admin` \| `supervisor` \| `agent`.
- `Tenant`: `id`, `name`, `default_locale`, `time_zone`, `version`, `my_role`.
- `ActiveTenant`: `id`, `name`, `role`.
- `TenantMembership`: `id`, `name`, `role`, `last_used_at` (nullable).
- `Member`: `user_id`, `display_name`, `email`, `role`, `joined_at`.
- `Invitation`: `id`, `email`, `role`, `invited_by` (`{user_id, display_name}`), `status` (`pending`\|`expired`), `last_sent_at`, `expires_at`.
- `InvitationPreview`: `tenant_name`, `inviter_name`, `email`, `role`, `account_state` (`none`\|`unverified`\|`verified`).
- Rate limit de `/invitations/*`: 20 cada 15 min por IP (como los tokens de la 0003).
- La empresa nunca viaja en la URL: `/tenant/...` siempre es la activa.

### Eventos
Ninguno de dominio (§2).

### Jobs
`tenancy.send_invitation` (cola `email`) con args `{tenant_id, invitation_id}`, único por esos dos mientras esté pendiente (`jobs.TenantArgs`).

### Configuración
| Variable | Uso | Por defecto |
|---|---|---|
| `TENANT_CREATION_ENABLED` | Personas con sesión pueden crear empresas | Igual que `SIGNUP_ENABLED` |

### CLI
`omni tenant create` (§4).

## 8. Datos

Una migración nueva. Plantilla RLS de la 0002 en las tablas con `tenant_id`.

- `tenants` (**global**, sin `tenant_id`, sin RLS: es la raíz, como `users`): `id uuid PK`, `name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100)`, `default_locale text NOT NULL DEFAULT 'es' CHECK (IN ('es','en'))`, `time_zone text NOT NULL DEFAULT 'UTC'`, `version integer NOT NULL DEFAULT 1`, `created_by uuid NULL REFERENCES users ON DELETE SET NULL`, `created_at`, `updated_at`. Solo guarda datos de configuración, nunca datos de clientes finales.
- `memberships` (RLS): `tenant_id uuid NOT NULL REFERENCES tenants ON DELETE CASCADE`, `user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE`, `role text NOT NULL CHECK (role IN ('admin','supervisor','agent'))`, `created_at`, `updated_at`, `last_used_at NULL`. `PRIMARY KEY (tenant_id, user_id)`; índice `(user_id)`; índice parcial `(tenant_id) WHERE role = 'admin'`.
  - Además de la política de empresa, una **política solo de lectura por persona**: `FOR SELECT USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid)`, para listar "mis empresas" sin empresa activa (ver §15 y la ADR propuesta).
- `invitations` (RLS): `id uuid PK`, `tenant_id uuid NOT NULL REFERENCES tenants ON DELETE CASCADE`, `email citext NOT NULL`, `role text NOT NULL CHECK (…)`, `invited_by uuid NULL REFERENCES users ON DELETE SET NULL`, `token_hash bytea NULL UNIQUE` (vacío hasta el primer envío), `expires_at`, `last_sent_at NULL`, `accepted_at NULL`, `accepted_by uuid NULL REFERENCES users ON DELETE SET NULL`, `revoked_at NULL`, `created_at`. `UNIQUE (tenant_id, id)` para FKs compuestas futuras. Índice único parcial `(tenant_id, email) WHERE accepted_at IS NULL AND revoked_at IS NULL`.
- `installation` (global, una fila): `id boolean PRIMARY KEY DEFAULT true CHECK (id)`, `setup_completed_at timestamptz NULL`. La migración inserta la fila; si ya hubiera empresas, la marca configurada.
- `sessions` (de identity) + `active_tenant_id uuid NULL REFERENCES tenants ON DELETE SET NULL`.
- **Retención:** las invitaciones aceptadas o revocadas se conservan (tabla pequeña, sirven de historial) hasta la spec de auditoría; un job global no podría borrarlas porque RLS no le deja ver ninguna empresa. Membresías borradas no dejan rastro en la tabla (sí en los logs de seguridad).

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Empresa | `accounts`, id entero secuencial | `tenants`, UUIDv7 | No se pueden adivinar ni enumerar |
| Pertenencia | `account_users` sin FK, ids nullable, rol entero | `memberships` con FK, `NOT NULL`, rol texto con `CHECK`, RLS | Integridad y aislamiento en la BD |
| Roles | administrator / agent (+ custom enterprise) | admin / supervisor / agent; permisos en lista del código | Supervisor base (ADR-0030); roles custom sin migrar |
| Último admin | Solo lo impide la pantalla | Bloqueo de la fila de la empresa + recuento | Dos cambios simultáneos no la dejan sin admin |
| Invitación | Usuario sin confirmar + `inviter_id`; existente entra sin aceptar | Tabla `invitations`, 7 días, hash del token, aceptación obligatoria | Consentimiento, caducidad, revocar y reenviar |
| Empresa de la petición | `account_id` en la URL; 404 vs 401 distinguibles | Empresa activa en la sesión; 404 uniforme | No hay enumeración y la empresa no viene del navegador |
| Quitar miembro | Borra la pertenencia y, si era la última, **al usuario** | Solo la membresía | La autoría de mensajes se conserva |
| Primer admin | Bandera en Redis, no atómico, crea un SuperAdmin | `installation` con `UPDATE … WHERE NULL` y código derivado de `AUTH_SECRET` | Atómico y sin estado en Valkey |
| Ajustes | JSONB fusionado en memoria, última escritura gana; zona horaria sin validar | Columnas tipadas, `version`, zona IANA validada | Sin pisar cambios ajenos |

Fuente: [chatwoot-tenancy-memberships.md](../../docs/research/chatwoot-tenancy-memberships.md).

## 9. UX

Pantallas en `web/apps/dashboard/src/modules/tenancy/presentation/` (ADR-0036), sencillas, en español fijo hasta la 0006, accesibles por teclado.

| Ruta | Contenido | Estados |
|---|---|---|
| `/welcome` | Sin empresas: "Crea tu empresa" (si está permitido) y "Si te invitaron, revisa tu correo" | Creación desactivada (solo el texto de invitación), creando, error por campo |
| Selector (en la cabecera actual) | Empresa activa y lista de las demás con su rol | Cambiando; tras cambiar se vacía la caché |
| `/invite?token=` | Empresa, quién invita, rol; según `account_state`: aceptar, iniciar sesión, o crear cuenta (nombre + contraseña) | Enlace no válido, email distinto (con "cerrar sesión"), aceptando, aceptada |
| `/settings/general` | Nombre, idioma, zona horaria (solo admin edita; el resto ve) | Guardando, guardado, conflicto de versión ("recarga") |
| `/settings/members` | Lista de miembros con rol; admin: cambiar rol, quitar; todos: "salir de la empresa". Sección de invitaciones (admin): invitar, pendientes/caducadas, reenviar, revocar | Vacío de invitaciones, `last_admin` explicado, confirmación antes de quitar o salir |
| `/setup` | Código de instalación, tu cuenta (email, nombre, contraseña) y nombre de la empresa | No disponible ("esta instalación ya está configurada"), código incorrecto, hecho (al login) |

- Guardia de rutas: con sesión pero sin empresa activa → el dashboard elige la más reciente; si no hay ninguna → `/welcome`. Un 403 `no_active_tenant` vacía la caché y repite esa lógica.
- Las acciones que el rol no permite no se muestran (el backend decide igual).
- `/invite` y `/setup` envían `Referrer-Policy: no-referrer` (ya global desde la 0003).

## 10. Observabilidad y auditoría

- **Métricas:** `omni_tenancy_tenants_created_total{via=signup|setup|cli|dev}`, `omni_tenancy_invitations_total{event=created|sent|accepted|revoked|resent}`, `omni_tenancy_last_admin_rejections_total`.
- **Logs de seguridad** (info, con `tenant_id`, `actor_user_id` y `target_user_id`; **sin emails ni tokens**): `tenant.created`, `tenant.updated`, `tenant.member_role_changed` (rol anterior y nuevo), `tenant.member_removed`, `tenant.member_left`, `tenant.invitation_created`, `tenant.invitation_accepted`, `tenant.invitation_revoked`, `tenant.active_changed`, `installation.setup_completed`. El código de instalación solo aparece en el warn de arranque.
- **Spans:** el middleware de empresa añade `omni.tenant_id` y `omni.role` al span de la petición.

## 11. Tests

- **Unitarios (Go):** permisos por rol; reglas de último admin con fakes; codificar y decodificar el token (empresa + secreto, entrada corrupta); código de instalación (estable, comparación en tiempo constante); validación de nombre, idioma y zona horaria; estados de la invitación.
- **Integración (Testcontainers):** crear empresa → admin + empresa activa; creación desactivada y límite diario; middleware: sin empresa activa, miembro, no miembro (403 y se limpia la sesión), cambio de rol visible en la siguiente petición; invitar → correo en Mailpit → aceptar con cuenta existente, con cuenta nueva y con cuenta sin confirmar; email distinto → 403; reenviar invalida el enlace anterior; revocar; caducada; `/setup` completo y con código incorrecto; `omni tenant create`; ajustes con `version`; política RLS por persona: lista solo sus membresías y no permite escribir.
- **Concurrencia (`/concurrency-test`):** 2 admins se degradan a la vez → queda 1; 10 aceptaciones simultáneas del mismo token → 1 membresía; 10 invitaciones simultáneas al mismo email → 1; 5 `/setup` simultáneos → 1 empresa.
- **Aislamiento de empresa** (cada endpoint): un admin de A no ve ni toca miembros, invitaciones ni ajustes de B (también adivinando ids); `POST /me/active-tenant` con una empresa ajena o inexistente → el mismo 404; un token de invitación de B con el id de empresa cambiado a A → `invalid_token`; con `app.user_id` fijado, una transacción no ve membresías de otra persona.
- **Logs:** las invitaciones no registran el email ni el token.
- **Frontend (Vitest + MSW):** casos de uso con puertos falsos; guardia (sin empresa → `/welcome`, una → se elige sola); selector vacía la caché; `/invite` en sus tres variantes; `/settings/members` oculta acciones según rol y muestra `last_admin`; conflicto de versión en ajustes.
- **E2E (Playwright):** `/setup` en una BD vacía con el código del log → login → invitar a otra persona → Mailpit → crear cuenta desde la invitación → login de la invitada → ve la empresa como agent; el admin la quita → la invitada va a `/welcome`. El E2E existente sigue en verde con la empresa demo.

## 12. Criterios de aceptación

- [x] Dada una persona con email confirmado y la creación permitida, cuando crea una empresa, entonces queda como admin, es su empresa activa y `GET /tenant` la devuelve.
- [x] Dada la creación desactivada, cuando alguien crea una empresa, entonces 403 `tenant_creation_disabled`; la sexta del día → 429.
- [x] Cuando una petición a `/tenant/...` llega sin empresa activa o de alguien que ya no es miembro, entonces 403 `no_active_tenant`.
- [x] Cuando alguien fija como activa una empresa de la que no es miembro o que no existe, entonces recibe el mismo 404.
- [x] Un agent o supervisor que intenta cambiar ajustes, roles o invitaciones recibe 403 `forbidden`.
- [x] Ningún cambio de rol, baja ni salida (ni dos a la vez) deja una empresa sin admin; el que fallaría recibe 409 `last_admin`.
- [x] Un cambio de rol o una baja se aplican en la siguiente petición de la persona afectada, sin cerrar su sesión.
- [x] Una invitación llega por correo, caduca a los 7 días, sirve una sola vez, se puede reenviar (el enlace anterior deja de valer) y revocar.
- [x] Una persona con cuenta solo entra en la empresa si acepta, con el mismo email; una sin cuenta la crea desde la invitación aunque el registro esté apagado, y queda con el email confirmado.
- [x] Quitar a alguien o que salga no borra su usuario.
- [x] Dos admins que guardan ajustes con la misma `version`: uno gana y el otro recibe 409 `version_conflict`.
- [x] En una instalación sin configurar, `/setup` con el código del log crea la persona admin y la empresa; después `/setup` responde `setup_done` y `GET /setup` da `available: false`; 5 envíos simultáneos crean una sola empresa.
- [x] `omni tenant create` crea una empresa con un usuario existente como admin y falla claro si no existe.
- [x] En desarrollo `dev@omni.local` entra directamente en "Empresa demo" como admin.
- [x] Ningún admin de la empresa A ve ni modifica datos de la empresa B (tests A/B de cada endpoint).
- [x] La BD no guarda tokens de invitación en claro y los logs no contienen emails, tokens ni el código fuera del warn de arranque.
- [x] Una pestaña que se quedó en otra empresa (otra pestaña cambió la activa) recibe 409 `active_tenant_changed`, no cambia nada y vuelve a cargar la empresa activa.
- [x] `make check` y `make test-int` en verde.

### Verificación (implementación, 2026-12-07)

Tests de integración en `internal/modules/tenancy` salvo que se indique otro paquete.

| # | Criterio | Cómo se verifica |
|---|---|---|
| 1 | Crear empresa → admin, activa, `GET /tenant` | `TestCreateTenant_AdminAndActive`, `TestCreateTenant_DefaultsFromProfileAndValidation`; Vitest `tenant-guard.test.tsx` |
| 2 | Creación desactivada → 403; sexta del día → 429 | `TestCreateTenant_DisabledAndDailyLimit` |
| 3 | Sin empresa activa o ya no miembro → 403 `no_active_tenant` | `TestSettings_WithoutActiveCompany`, `TestMiddleware_NoLongerMemberClearsTheSession` |
| 4 | Empresa ajena o inexistente → el mismo 404 | `TestSetActiveTenant`, `TestIsolation_ActiveTenantForeignOrMissingIsTheSame404` |
| 5 | agent/supervisor → 403 `forbidden` en ajustes, roles e invitaciones | `TestSettings_ReadAndOptimisticUpdate`, `TestMembers_ListAndRoles`, `TestInvite_*`; Vitest `settings-pages.test.tsx` (acciones ocultas) |
| 6 | Nunca sin admin, también a la vez → 409 `last_admin` | `TestMembers_LastAdmin`, `TestConcurrent_TwoDemotionsLeaveOneAdmin` (falla sin el bloqueo de la fila del tenant), `TestConcurrent_DemoteAndLeaveLeaveOneAdmin` |
| 7 | Cambio de rol o baja en la siguiente petición sin cerrar sesión | `TestMiddleware_ActiveCompanyAndRole`, `TestMiddleware_NoLongerMemberClearsTheSession`; E2E `tenancy.spec.ts` |
| 8 | Invitación por correo, 7 días, un uso, reenviar invalida, revocar | `TestInvite_CreatesAndEnqueues`, `TestInvitationEmail_SentWithLinkInCompanyLanguage` (Mailpit), `TestInvite_ExpiredIsListedResentAndReplaced`, `TestInvite_RevokeAndNotPending`, `TestInvitationToken_InvalidIsUniform`, `TestConcurrent_TenAcceptsSameToken`, `TestConcurrent_AcceptWhileRevoking` |
| 9 | Aceptar solo con el mismo email; cuenta nueva aunque el registro esté apagado, confirmada | `TestAccept_WithSessionJoinsAndActivates`, `TestAccept_OtherEmailIsRejectedAndInvitationStaysOpen`, `TestAcceptNew_NewAccountFromTheEmailLink` (`SIGNUP_ENABLED=false`), `TestAcceptNew_ClaimsUnconfirmedAccount`, `TestAcceptNew_ConfirmedAccountKeepsInvitationOpen`; E2E `tenancy.spec.ts` |
| 10 | Quitar o salir no borra el usuario | `TestMembers_RemoveAndLeave` |
| 11 | Misma `version` → uno gana, otro 409 `version_conflict` | `TestSettings_ReadAndOptimisticUpdate`, `TestQueries_UpdateTenantVersionAndActiveTenantCleared`; Vitest `settings-pages.test.tsx` |
| 12 | `/setup` con el código del log; después `setup_done` y `available: false`; 5 a la vez → 1 empresa | `TestSetup_FirstAdmin`, `TestSetup_ExistingEmailRollsBack`, `TestSetup_ClosedByAnyCompany`, `TestConcurrent_FiveSetups`; Vitest `join-pages.test.tsx`. El E2E solo comprueba `/setup` cerrado: el backend del E2E corre en desarrollo y ya tiene "Empresa demo" |
| 13 | `omni tenant create` con usuario existente; error claro si no existe | `TestTenantCreate_ExistingAdmin` (`cmd/omni`), `TestTenantCreate_Arguments` |
| 14 | En desarrollo `dev@omni.local` entra en "Empresa demo" como admin | `TestDevelopment_DemoCompany`; E2E `tenancy.spec.ts` |
| 15 | Ningún admin de A ve ni toca datos de B | `TestIsolation_AdminOfAGetsNothingOfB`, `TestIsolation_TokenOfBInAIsInvalid`, `TestIsolation_ForUserSeesOnlyOwnMemberships`, `TestQueries_ForUserReadsOnlyOwnMembershipsAndCannotWrite`, `TestSchema_TenantTablesHaveForcedRLS` (`internal/platform/tx`) |
| 16 | Sin tokens en claro en BD; logs sin emails, tokens ni código (salvo el warn) | `TestInvitationEmail_SentWithLinkInCompanyLanguage` (solo el SHA-256), `TestAcceptNew_NewAccountFromTheEmailLink`, `TestSetup_FirstAdmin` (el código aparece una vez) |
| 18 | Una pestaña que se quedó en otra empresa recibe 409 `active_tenant_changed`, no cambia nada y vuelve a cargar la empresa activa (§4) | `TestIsolation_StaleTabGetsActiveTenantChanged`, `TestTenantMiddleware_ExpectedTenantHeader`, `TestAuthorize_ExpectedTenant`; Vitest `custom-fetch.test.ts`, `query-client.test.ts`; E2E `tenancy.spec.ts` |
| 17 | `make check` y `make test-int` en verde | Ejecutados al cerrar cada tarea y en la verificación final |

## 13. Rollout

- Migración solo aditiva. La fila de `installation` se crea sin configurar (no hay empresas todavía).
- `TENANT_CREATION_ENABLED` documentada en `.env.example`; en el SaaS hereda `SIGNUP_ENABLED=true`.
- Una instalación propia nueva: arrancar, leer el código en el log, abrir `/setup`. Se documenta en `docs/guides/LOCAL_SETUP.md` y en la guía de self-hosted.
- Se actualizan `docs/GLOSSARY.md` (empresa activa, invitación, código de instalación), `docs/DOMAIN_MODEL.md` (Session con empresa activa, Installation) y `docs/MULTITENANCY_SECURITY.md` §2 (cómo se resuelve la empresa).
- Sin feature flag: hasta ahora no había empresas.

## 14. Clarificaciones

Decisiones del interrogatorio (Diego aceptó todas las recomendaciones, 2026-12-07):
- P: ¿Una spec o varias? → R: Una sola spec del módulo `tenancy`. (Diego, 2026-12-07)
- P: ¿Quién crea empresas? → R: En el SaaS cualquier persona con email confirmado (5 al día); en instalación propia solo `/setup` y `omni tenant create`. Quien crea queda admin. (Diego, 2026-12-07)
- P: ¿Cómo sabe el servidor la empresa de cada petición? → R: Empresa activa guardada en la sesión, cambiada con el selector y comprobada en cada petición. Dos pestañas del mismo navegador ven la misma empresa. (Diego, 2026-12-07)
- P: ¿Roles y permisos? → R: `admin`, `supervisor`, `agent` fijos; solo el admin gestiona miembros, invitaciones y ajustes; permisos en una lista del código. (Diego, 2026-12-07)
- P: ¿Último admin? → R: Nunca se queda una empresa sin admin, garantizado por PostgreSQL; sin rol propietario. (Diego, 2026-12-07)
- P: ¿Invitaciones? → R: 7 días, un solo uso, reenviar y revocar, una pendiente por email y empresa, aceptación obligatoria, mismo email, cuenta nueva desde la invitación aunque el registro esté apagado. (Diego, 2026-12-07)
- P: ¿Quitar o salir? → R: Se borra solo la membresía, nunca la persona; las conversaciones las decide su spec. (Diego, 2026-12-07)
- P: ¿Cambio de rol? → R: Efecto en la siguiente petición. (Diego, 2026-12-07)
- P: ¿Primer admin de instalación propia? → R: `/setup` con código de un solo uso escrito en el log mientras no haya empresas; atómico. (Diego, 2026-12-07)
- P: ¿Ajustes generales? → R: Nombre, idioma por defecto, zona horaria; conflicto 409 si dos admins guardan a la vez. (Diego, 2026-12-07)
- P: ¿Qué queda fuera? → R: Suspender/borrar empresas, panel de plataforma, roles personalizados, tokens de API, equipos, diseño final. (Diego, 2026-12-07)
- Decididas por Claude, presentadas en la puerta 1 sin objeción (2026-12-07): cualquier miembro ve la lista de miembros; tras el login se abre la última empresa usada (si hay una sola, se elige sola; sin ninguna, `/welcome`); 50 invitaciones por hora y empresa.

### Clarificaciones (2026-12-07)
- P: ¿Cómo se listan "mis empresas" sin empresa activa, si RLS solo deja ver la empresa fijada? → R: `tenants` es tabla global (solo configuración); `memberships` añade una política `FOR SELECT` por persona (`app.user_id`, fijado por `tx.ForUser` desde la sesión); escribir sigue exigiendo empresa. ADR-0037 aceptada. (Diego, 2026-12-07)
- P: ¿Cómo se encuentra una invitación desde el enlace? → R: El token lleva dentro el id de la empresa; se busca el hash solo en esa empresa y un id cambiado no encuentra nada. (Diego, 2026-12-07)
- P: ¿Código de `/setup` aleatorio guardado o derivado? → R: Derivado de `AUTH_SECRET` (HMAC), igual en todos los procesos, sin guardarlo; deja de valer al existir la primera empresa. (Diego, 2026-12-07)
- P: Tras crear la cuenta desde una invitación, ¿entra directamente? → R: No: va al login con el email escrito, como el reset de la 0003. (Diego, 2026-12-07)
- P: (revisión de la implementación) Una pestaña que se quedó en la empresa A, después de que otra pestaña cambiara a B, actuaría sobre B creyendo estar en A. ¿Se bloquea? → R: Sí, en este PR: cabecera `X-Omni-Tenant` con la empresa esperada y 409 `active_tenant_changed` si no coincide (§4). (Diego, 2026-12-07)

## 15. Preguntas abiertas
Ninguna.
