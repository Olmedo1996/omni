# 0003 · Login local con email y contraseña

**Estado:** Implemented (2026-12-07; aprobada por Diego el 2026-12-06) · **Módulo dueño:** identity (backend `internal/modules/identity`, frontend `web/apps/dashboard/src/modules/identity`) · **Fecha:** 2026-12-06

> Segunda spec de la Fase 1 en el backlog de la [spec 0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs). Depende de la [0002](../0002-platform-foundation/spec.md) (implementada) y de la estructura de frontend de [ADR-0036](../../docs/adr/0036-frontend-hexagonal-modules.md) (PR #14). Cubre I1, I5 e I6 de [chatwoot-features.md](../../docs/research/chatwoot-features.md) y el paso de login del journey A1.

## 1. Problema

Hoy omni no tiene login: fuera de desarrollo nadie se autentica (`auth.Anonymous`) y en desarrollo **todas** las peticiones son un usuario falso (`DevAuthenticator`). Ninguna spec posterior (empresas, inboxes, conversaciones) puede proteger nada sin saber quién hace la petición.

Chatwoot ([chatwoot-identity-auth.md](../../docs/research/chatwoot-identity-auth.md)) resuelve el login con Devise y tokens de dos meses que el navegador guarda en una cookie **legible por JavaScript**: un XSS roba la sesión. Mezcla contraseña, SSO, MFA y sesiones en la tabla `users`, el enlace de confirmación no caduca y el email no es único en la base de datos.

Además, Diego quiere añadir Google y Keycloak más adelante (spec 0020) sin rehacer el login: el método de entrada tiene que estar separado del usuario desde el principio (ADR-0031).

## 2. Objetivos / No objetivos

### Objetivos
- Registro con email, nombre y contraseña, controlado por `SIGNUP_ENABLED`. Registrarse crea solo la persona (sin empresa).
- Confirmación de email obligatoria antes del primer login, con enlace de 24 h y reenvío.
- Login y logout con **sesión de servidor** guardada en PostgreSQL y cookie `HttpOnly` + protección CSRF (ADR-0020). Sin JWT ni tokens legibles por JavaScript.
- Recuperación de contraseña con enlace de 1 h de un solo uso.
- Perfil: nombre, idioma (es/en) y zona horaria; cambio de contraseña con la actual.
- Sesiones activas: listar, cerrar una, cerrar todas las demás.
- Contraseñas con Argon2id; mínimo 10 caracteres; lista de contraseñas comunes.
- Rate limit por IP y por email en las acciones sensibles, sin bloqueo de cuenta.
- Envío de correos por SMTP genérico en segundo plano (River), en es/en.
- Métodos de autenticación separados del usuario (`auth_identities`, proveedor `local`), listos para `oidc` en la 0020.
- Pantallas en el dashboard: login, registro, confirmar email, olvidé y restablecer contraseña, perfil con contraseña y sesiones; guardia de rutas autenticadas.
- Quitar `DevAuthenticator`; en desarrollo, un usuario de prueba con contraseña conocida.

### No objetivos (van en la spec indicada)
- Empresas, membresías, roles, invitaciones, empresa activa en la sesión, primer admin de una instalación propia → 0004.
- Diseño final (shell de 3 columnas, `packages/ui`, tema, i18n de la interfaz) → 0006. Aquí las pantallas son sencillas y con textos en español fijo.
- Google, Keycloak y OIDC genérico, forzar SSO → 0020.
- MFA TOTP → 0033.
- Avatar (necesita subida de archivos) y cambio de email (necesita su propia confirmación) → spec posterior de perfil.
- Tokens de API para integraciones (ADR-0020) → spec que los necesite.
- Tabla de auditoría consultable → spec de auditoría; aquí los eventos de seguridad van a logs estructurados.
- Borrar cuentas sin confirmar → se decidirá con datos reales (§14).

## 3. Actores, tenant y permisos

- **Visitante anónimo:** puede registrarse (si `SIGNUP_ENABLED`), confirmar email, pedir reenvío, iniciar sesión, pedir y usar un enlace de recuperación. Sujeto a rate limit.
- **Usuario autenticado:** ve y edita **su** perfil, cambia **su** contraseña, ve y cierra **sus** sesiones, cierra sesión. Nunca ve ni toca datos de otro usuario: un id de sesión ajeno responde 404.
- **Operador** de la instalación: configura SMTP, `APP_PUBLIC_URL`, `AUTH_SECRET` y `SIGNUP_ENABLED`.
- **Worker** (`worker`/`all`): envía los correos y limpia sesiones y tokens caducados.
- **Empresa (tenant):** esta spec **no** crea datos con `tenant_id`. `users`, `auth_identities`, `sessions` y `auth_tokens` son globales (el usuario es global, GLOSSARY) y se usan con `tx.WithoutTenant`. Ser usuario no da acceso a ninguna empresa (0004). La 0004 añadirá la empresa activa a la sesión.

## 4. Flujos

### Registro
1. El visitante envía email, nombre, contraseña y la zona horaria del navegador (`POST /api/v1/auth/signup`; `UTC` si falta o no es válida). El idioma de los correos sale de `Accept-Language` (es si no hay coincidencia).
2. Si `SIGNUP_ENABLED=false` → 403 `signup_disabled`.
3. Se valida el formato del email y la contraseña (§5). Error → 422 con `errors` por campo.
4. En una transacción global: `INSERT INTO users … ON CONFLICT (email) DO NOTHING`.
   - Fila nueva → se crea su `auth_identity` `local` con el hash y se encola `identity.send_verification_email`.
   - Email ya existente y confirmado → se encola `identity.send_account_exists` al dueño (el correo le invita a iniciar sesión o recuperar la contraseña).
   - Email ya existente sin confirmar → se encola `identity.send_finish_signup`: un enlace de "termina tu registro: elige tu contraseña" (token de propósito `password_reset`, 1 h, página `/reset-password`). Al usarlo se fija la contraseña nueva, se confirma el email y se cierran las sesiones, igual que un reset. La contraseña guardada no cambia hasta entonces. Motivo (decisión de Diego, 2026-12-07, tras la revisión): si alguien registra antes el email de otra persona con su contraseña, cuando la persona dueña del email se registra recibe este enlace y la cuenta queda con **su** contraseña, no con la del atacante. Riesgo residual aceptado: que esa persona pulse el correo de confirmación que no pidió (el del primer registro) o pida un reenvío de confirmación en vez de registrarse.
5. Respuesta **siempre** 202 con el mismo cuerpo ("revisa tu correo"), exista o no la cuenta.

### Confirmación de email
1. El correo lleva `APP_PUBLIC_URL/verify-email?token=…`. La página envía el token (`POST /api/v1/auth/email-verification`) y borra el token de la URL.
2. Token válido, de propósito `email_verification`, sin usar y no caducado → se marca usado y `users.email_verified_at = now()` → 204. La página lleva al login con "email confirmado".
3. Token inválido, usado o caducado → 400 `invalid_token`; la página ofrece reenviar.
4. Reenvío (`POST /api/v1/auth/email-verification/resend` con email) → 202 siempre; solo encola si el usuario existe y no está confirmado.

### Login
1. `POST /api/v1/auth/login` con email y contraseña. Rate limit por email y por IP (§5).
2. Usuario inexistente → se verifica contra un hash ficticio (mismo tiempo de respuesta) → 401 `invalid_credentials`.
3. Contraseña incorrecta → 401 `invalid_credentials` (mismo cuerpo).
4. Contraseña correcta pero email sin confirmar → 403 `email_not_verified` (solo se revela a quien conoce la contraseña); la pantalla ofrece reenviar.
5. Correcto → se crea una sesión nueva (nunca se reutiliza una anterior), se fijan las cookies de sesión y CSRF y responde 200 con el usuario. Si los parámetros de Argon2id cambiaron, se rehace el hash en la misma petición.

### Petición autenticada
1. El middleware lee la cookie de sesión, busca `sessions.token_hash = sha256(token)` y comprueba que no está revocada ni caducada (7 días sin uso o 30 días desde el login).
2. Si es válida, pone el `Principal` (usuario y sesión) en el contexto y actualiza `last_seen_at` solo si tiene más de 1 minuto.
3. Métodos que cambian datos (`POST`, `PUT`, `PATCH`, `DELETE`) exigen la protección CSRF (§5). Falla → 403 `csrf_failed`.
4. Sin sesión válida en un endpoint protegido → 401 `unauthorized` (código genérico ya publicado por la 0002) y se borran las cookies.

### Logout
`POST /api/v1/auth/logout` → revoca la sesión actual, borra las cookies → 204. Sin sesión también 204 (idempotente).

### Olvidé mi contraseña
1. `POST /api/v1/auth/password/forgot` con email → 202 siempre. Solo si el usuario existe se encola `identity.send_password_reset`.
2. El correo lleva `APP_PUBLIC_URL/reset-password?token=…` (1 h, un solo uso).
3. `POST /api/v1/auth/password/reset` con token y contraseña nueva → valida la contraseña, guarda el hash, marca el token usado, **revoca todas las sesiones** del usuario, marca el email como confirmado (demostró acceso al buzón) e invalida los demás tokens de recuperación → 204. No inicia sesión: la pantalla lleva al login.
4. Token inválido, usado o caducado → 400 `invalid_token`.

### Perfil, contraseña y sesiones
- `GET /api/v1/me` → usuario con `locale`, `time_zone` y `email_verified`.
- `PATCH /api/v1/me` → nombre, idioma (`es`, `en`) y zona horaria (IANA válida) → 200 con el usuario.
- `POST /api/v1/me/password` con la contraseña actual y la nueva → 204; revoca **las demás** sesiones (la actual sigue). Contraseña actual incorrecta → 422 en `current_password`.
- `GET /api/v1/me/sessions` → sesiones activas del usuario: id, navegador (user agent recortado), IP, inicio, última actividad y si es la actual.
- `DELETE /api/v1/me/sessions/{id}` → revoca esa sesión → 204. Si no es del usuario o no existe → 404 (no revela si existe). Cerrar la actual equivale a logout.
- `POST /api/v1/me/sessions/revoke-others` → revoca todas menos la actual → 204.

### Correos (worker)
Los jobs llevan solo `user_id` y `locale`; **nunca** el token. El worker:
1. En una transacción: invalida los tokens sin usar del mismo propósito, crea uno nuevo (guarda solo su hash) y hace commit.
2. Fuera de la transacción: envía el correo por SMTP.
3. Si SMTP falla, River reintenta; el reintento crea otro token y el anterior queda invalidado, así que solo el último enlace enviado funciona.

### Alternativos y de fallo
- Valkey caído: el rate limit de login deja pasar (igual que el límite general de la 0002) y lo registra como warning.
- SMTP caído: la petición responde 202 igual; el job reintenta con backoff (máx. 8 intentos) y luego queda descartado con su error en el log.
- PostgreSQL caído: 503 como el resto de la API.
- Dos pestañas: el logout de una invalida la sesión en las dos; la otra recibe 401 en su siguiente petición y va al login con "tu sesión terminó".

## 5. Reglas de negocio e invariantes

- **Email:** se compara sin mayúsculas (`citext`, ya único en `users`) y se recorta. Formato con `net/mail` y máx. 254 caracteres.
- **Contraseña:** entre 10 y 128 caracteres (contados como caracteres Unicode, no bytes), sin reglas de composición, no puede estar en la lista embebida de 10.000 contraseñas más comunes (comparación sin mayúsculas) ni ser igual al email. Códigos: `password_too_short`, `password_too_long`, `password_too_common`, `password_equals_email`.
- **Hash:** Argon2id con los parámetros mínimos de OWASP (m=19 MiB, t=2, p=1), sal aleatoria de 16 bytes y formato PHC. Como cada hash usa 19 MiB, un semáforo limita los cálculos simultáneos por proceso (`AUTH_HASH_CONCURRENCY`, por defecto 4); si está lleno, la petición espera hasta 5 s y luego responde 503.
- **Sin enumeración:** registro, reenvío y "olvidé" responden 202 con el mismo cuerpo; login responde el mismo 401 exista o no la cuenta y con tiempo equivalente.
- **Sesión:** token aleatorio de 32 bytes; en la BD solo su SHA-256. Caduca a los 7 días sin uso o a los 30 días del login, lo que llegue antes. Una sesión revocada no vuelve a valer.
- **Cookies:** `__Host-omni_session` (`HttpOnly; Secure; SameSite=Lax; Path=/`, `Max-Age` = 30 días). En desarrollo sobre `http://localhost` se llaman `omni_session`/`omni_csrf` y sin `Secure`.
- **CSRF (doble envío firmado):** al crear la sesión se fija la cookie legible `__Host-omni_csrf` = HMAC-SHA256(`AUTH_SECRET`, id de sesión). El frontend la copia en la cabecera `X-CSRF-Token`. El servidor recalcula el HMAC de la sesión y compara en tiempo constante. Además, toda petición que cambia datos (también sin sesión: login, registro) debe traer `Origin` igual a `APP_PUBLIC_URL` o `Sec-Fetch-Site: same-origin`; si no → 403 `csrf_failed`.
- **Tokens de un solo uso:** 32 bytes aleatorios en base64url; en la BD solo su SHA-256, su propósito, su caducidad y cuándo se usó. Consumir uno es un `UPDATE … SET used_at = now() WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now() RETURNING …`.
- **Cambiar contraseña** (perfil o recuperación) actualiza `password_changed_at` y revoca sesiones como dice §4.
- **Rate limit** (clave en Valkey = HMAC del email o de la IP con `RATE_LIMIT_KEY`, así el email no queda en claro); 429 `rate_limited` con `Retry-After`:

| Acción | Por email | Por IP |
|---|---|---|
| Login | 10 cada 15 min | 30 cada 5 min |
| Registro | — | 5 cada 30 min |
| Reenviar confirmación | 5 por hora | 10 cada 30 min |
| Olvidé mi contraseña | 5 por hora | 10 cada 30 min |
| Restablecer / confirmar con token | — | 20 cada 15 min |
| Cambiar contraseña | 5 cada 15 min (por usuario) | — |

  El límite por IP de login es más alto que el de Chatwoot (5 cada 5 min) porque una oficina entera de agentes puede salir por la misma IP.
- **Sin bloqueo de cuenta:** nunca se bloquea una cuenta por intentos fallidos.
- **Usuario de desarrollo:** solo con `APP_ENV=development`, el arranque crea o actualiza `dev@omni.local` confirmado, con contraseña `DEV_USER_PASSWORD` (por defecto `omni-dev-password`). Con otro `APP_ENV` no existe ni se crea.

## 6. Concurrencia e idempotencia

| Operación concurrente | Qué garantiza | Mecanismo |
|---|---|---|
| Dos registros con el mismo email a la vez | Un solo usuario; el otro recibe la misma respuesta 202 y el correo que toque según el estado del usuario (confirmación, deduplicada por la unicidad del job, o "ya tienes cuenta") | `UNIQUE (email)` + `ON CONFLICT DO NOTHING RETURNING` |
| Dos usos del mismo token (doble clic, dos pestañas) | Solo uno gana; el otro recibe `invalid_token` | `UPDATE … WHERE used_at IS NULL … RETURNING` en una sentencia |
| Recuperar contraseña mientras se inicia sesión | La sesión creada antes del cambio queda revocada | Revocación por `user_id` en la misma transacción que el hash nuevo; el login crea la sesión después de leer el hash |
| Varios "olvidé" seguidos | Como mucho un job pendiente por usuario y tipo | Job único de River por `(kind, user_id)` en estados pendientes; además rate limit |
| Logout o revocar dos veces | Igual que una vez | `UPDATE … SET revoked_at = now() WHERE revoked_at IS NULL` |
| `last_seen_at` desde muchas peticiones | Sin contención | Solo se escribe si tiene más de 1 minuto; condición en el `WHERE` |
| Reintento de un job de correo | Solo el último enlace enviado funciona | Cada intento invalida los tokens anteriores del mismo propósito |

Encolar siempre con `jobs.InsertTx` dentro de la transacción del cambio. Ninguna llamada a SMTP dentro de una transacción.

## 7. Contratos

### API (OpenAPI, `contracts/openapi/paths/identity.yaml`)
Todas bajo `/api/v1`. Errores en problem+json con `code` (0002).

| Método y ruta | Auth | Éxito | Errores |
|---|---|---|---|
| `POST /auth/signup` | — | 202 | 403 `signup_disabled`, 422, 429 |
| `POST /auth/email-verification` | — | 204 | 400 `invalid_token`, 429 |
| `POST /auth/email-verification/resend` | — | 202 | 422, 429 |
| `POST /auth/login` | — | 200 `Me` + cookies | 401 `invalid_credentials`, 403 `email_not_verified`, 422, 429 |
| `POST /auth/logout` | opcional | 204 | — |
| `POST /auth/password/forgot` | — | 202 | 422, 429 |
| `POST /auth/password/reset` | — | 204 | 400 `invalid_token`, 422, 429 |
| `GET /me` | sesión | 200 `Me` | 401 |
| `PATCH /me` | sesión + CSRF | 200 `Me` | 401, 403 `csrf_failed`, 422 |
| `POST /me/password` | sesión + CSRF | 204 | 401, 403, 422, 429 |
| `GET /me/sessions` | sesión | 200 `{ items: Session[] }` | 401 |
| `DELETE /me/sessions/{id}` | sesión + CSRF | 204 | 401, 403, 404 |
| `POST /me/sessions/revoke-others` | sesión + CSRF | 204 | 401, 403 |

- `Me` gana `locale` (`es`|`en`), `time_zone` (string IANA) y `email_verified` (bool). Cambio compatible: solo añade campos.
- `Session`: `id`, `user_agent`, `ip`, `created_at`, `last_seen_at`, `current`.
- Cualquier endpoint protegido de specs posteriores responde 401 `unauthorized` (código genérico ya publicado por la 0002) y 403 `csrf_failed` igual.
- Cabeceras de respuesta en `/api/v1/auth/*` y `/api/v1/me*`: `Cache-Control: no-store`.

### Eventos
Ninguno de dominio en esta spec (ningún otro módulo los consume todavía).

### Jobs (cola `email`, River)
`identity.send_verification_email`, `identity.send_password_reset`, `identity.send_account_exists`, `identity.send_finish_signup` con args `{user_id, locale}`; únicos por `(kind, user_id)` mientras estén pendientes. `identity.cleanup_auth` periódico (diario) en la cola `default`.

### Configuración (variables de entorno)
| Variable | Uso | Obligatoria |
|---|---|---|
| `APP_PUBLIC_URL` | Base de los enlaces de los correos y origen permitido para CSRF | Sí en producción; en desarrollo `http://localhost:5173` |
| `AUTH_SECRET` | Clave HMAC del token CSRF (≥ 32 bytes) | Sí en producción |
| `SIGNUP_ENABLED` | Permite el registro público | No; por defecto `false` (el SaaS la pone a `true`) |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`, `SMTP_TLS` (`none`\|`starttls`\|`tls`) | Envío de correo | `SMTP_HOST` y `SMTP_FROM` en producción; en desarrollo Mailpit (`localhost:1025`, `none`) |
| `AUTH_HASH_CONCURRENCY` | Cálculos de Argon2id simultáneos por proceso | No; 4 |
| `DEV_USER_PASSWORD` | Contraseña del usuario de desarrollo | Solo desarrollo |

## 8. Datos

Una migración nueva (no se tocan las fusionadas). Todas las tablas son **globales** (sin `tenant_id`, sin RLS: el test de esquema de la 0002 solo exige RLS a tablas con `tenant_id`).

- `users` (existente) + `email_verified_at timestamptz NULL`, `locale text NOT NULL DEFAULT 'es' CHECK (locale IN ('es','en'))`, `time_zone text NOT NULL DEFAULT 'UTC'`.
- `auth_identities`: `id uuid PK`, `user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE`, `provider text NOT NULL CHECK (provider IN ('local'))` (la 0020 amplía el `CHECK`), `subject text NOT NULL` (para `local`, el id del usuario), `password_hash text NULL` (obligatoria si `provider = 'local'`, `CHECK`), `password_changed_at timestamptz NULL`, `created_at`, `updated_at`. `UNIQUE (provider, subject)`; índice único parcial `(user_id) WHERE provider = 'local'`.
- `sessions`: `id uuid PK`, `token_hash bytea NOT NULL UNIQUE`, `user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE`, `auth_method text NOT NULL` (`local`), `user_agent text NULL` (máx. 256), `ip inet NULL`, `created_at`, `last_seen_at`, `revoked_at NULL`. Índice `(user_id) WHERE revoked_at IS NULL`. La 0004 añade la empresa activa.
- `auth_tokens`: `id uuid PK`, `user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE`, `purpose text NOT NULL CHECK (purpose IN ('email_verification','password_reset'))`, `token_hash bytea NOT NULL UNIQUE`, `expires_at timestamptz NOT NULL`, `used_at NULL`, `created_at`. Índice `(user_id, purpose) WHERE used_at IS NULL`.
- **Retención:** el job diario borra sesiones revocadas o caducadas hace más de 30 días y tokens caducados o usados hace más de 7 días.
- **Usuario de desarrollo existente:** se completa al arrancar en desarrollo (confirmado + identidad local).

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (develop, v4.11.2-1416) | omni | Por qué cambia |
|---|---|---|---|
| Método de login | `users.provider`, `users.uid`, `encrypted_password` | `auth_identities` (`local` hoy, `oidc` en 0020) | Añadir un proveedor no toca `users` (ADR-0031) |
| Sesión | `users.tokens` (json), token de 2 meses en cookie legible por JS | Tabla `sessions` con hash del token, cookie `HttpOnly`, 7 días sin uso / 30 máx. | XSS no roba la sesión; revocación inmediata (ADR-0020) |
| Confirmación y recuperación | `confirmation_token`, `reset_password_token` en `users`; confirmación sin caducidad | `auth_tokens` con hash, propósito, caducidad y un solo uso | Un volcado de BD no da enlaces válidos; caducan |
| Email | `users.email` con índice no único | `citext UNIQUE` (ya en 0001) | Sin cuentas duplicadas por mayúsculas |
| Contraseña | bcrypt, 6..128 | Argon2id, 10..128, lista de comunes | Recomendación actual de OWASP/NIST |
| Intentos fallidos | rack-attack por IP y email, sin bloqueo | Igual, en Valkey con claves HMAC | Se copia; el email no queda en claro |
| Registro | Crea usuario y cuenta a la vez | Solo usuario; empresa en 0004 | Usuarios globales con membresías |
| Trazas de login | `trackable` en `users` | `sessions.created_at/last_seen_at/ip/user_agent` | Una fila por sesión, no por usuario |

Fuente: [chatwoot-identity-auth.md](../../docs/research/chatwoot-identity-auth.md).

## 9. UX

Pantallas en `web/apps/dashboard/src/modules/identity/presentation/` (ADR-0036), sencillas, en español fijo hasta la 0006, accesibles por teclado (foco en el primer campo, `Enter` envía, errores asociados al campo con `aria-describedby`):

| Ruta | Contenido | Estados |
|---|---|---|
| `/login` | Email, contraseña, enlaces a registro y "olvidé". `?redirect=` (solo rutas internas) y `?expired=1` ("tu sesión terminó") | Enviando (botón deshabilitado), credenciales incorrectas, email sin confirmar con botón "reenviar", demasiados intentos con el tiempo de espera, sin conexión |
| `/signup` | Email, nombre, contraseña con la regla visible ("mínimo 10 caracteres") | Errores por campo, registro desactivado, "revisa tu correo" |
| `/verify-email?token=` | Confirma al abrir; quita el token de la URL | Confirmando, confirmado (enlace al login), enlace no válido con formulario de reenvío |
| `/forgot-password` | Email | "Si existe una cuenta, te llegará un correo" |
| `/reset-password?token=` | Contraseña nueva; quita el token de la URL | Errores de contraseña, enlace no válido, hecho (enlace al login) |
| `/settings/profile` | Perfil (nombre, idioma, zona horaria), cambiar contraseña, sesiones activas con "cerrar" y "cerrar las demás" | Guardando, guardado, errores por campo, lista vacía imposible (siempre está la actual) |

- **Guardia:** ruta de layout sin path con `beforeLoad` que usa `currentUserQueryOptions`; sin sesión → `/login?redirect=<ruta>`. Desde `/login` con sesión → `/`.
- Un 401 a mitad de uso limpia la caché de Query y lleva a `/login?expired=1`.
- Las páginas con token usan `Referrer-Policy: no-referrer` (el backend la envía para todo el dashboard).
- La cabecera `X-CSRF-Token` la añade un único sitio (envoltorio de `fetch` usado por el cliente generado); los adaptadores no la gestionan a mano.
- `/` sigue mostrando el saludo de la 0001, ahora detrás de la guardia, con un botón "cerrar sesión" y enlace al perfil.
- Formularios con React Hook Form + Zod (`web/CLAUDE.md`); las reglas de contraseña del cliente son una ayuda, el backend decide.

## 10. Observabilidad y auditoría

- **Métricas OTel:** `omni_auth_login_total{result=success|invalid_credentials|not_verified|rate_limited}`, `omni_auth_signup_total{result}`, `omni_auth_password_reset_total{step=requested|completed}`, `omni_email_sent_total{kind,result}`, `omni_auth_hash_wait_seconds` (histograma de espera del semáforo).
- **Logs de seguridad** (nivel info, estructurados, con `user_id` y `session_id`, **sin email, contraseña, token ni cookie**): `auth.login_succeeded`, `auth.login_failed` (sin `user_id` si no existe; con hash de IP), `auth.logout`, `auth.password_changed`, `auth.password_reset_completed`, `auth.session_revoked`, `auth.email_verified`.
- **Spans:** login, registro y uso de token con atributos `auth.result`; nunca el email.
- Valkey caído en rate limit de login → warning con contador `omni.ratelimit.errors` (OTel; `omni_ratelimit_errors_total` en Prometheus, ya de la 0002).

## 11. Tests

- **Unitarios (Go):** política de contraseñas (longitud Unicode, comunes, igual al email); Argon2id (verificar, rechazar, detectar parámetros antiguos); HMAC de CSRF; caducidad de sesión (7 días sin uso, 30 máx.) con `platform/clock`; validación de email, idioma y zona horaria.
- **Integración (Testcontainers, PostgreSQL + Valkey + Mailpit o servidor SMTP de prueba):** registro completo hasta login; registro con email existente (202 y correo "ya tienes cuenta"); token usado, caducado y de otro propósito; recuperación revoca todas las sesiones; cambio de contraseña revoca las demás; sesión revocada da 401; CSRF sin cabecera, con cabecera de otra sesión y con `Origin` ajeno → 403; rate limit de login por email y por IP → 429 con `Retry-After`; job de correo reintenta tras fallo SMTP y solo el último enlace vale; limpieza diaria.
- **Concurrencia (`/concurrency-test`):** 20 registros simultáneos con el mismo email → 1 usuario; 10 usos simultáneos del mismo token → 1 éxito; recuperación y login simultáneos → ninguna sesión creada antes del cambio sobrevive.
- **Aislamiento entre usuarios (equivalente al de tenant):** el usuario A no puede listar ni revocar sesiones de B (404) ni leer su perfil.
- **Enumeración:** registro, reenvío y "olvidé" con email existente e inexistente devuelven el mismo status y cuerpo; login con usuario inexistente tarda lo mismo que con contraseña incorrecta (tolerancia amplia).
- **Logs:** test que captura los logs de un login fallido y comprueba que no contienen el email ni la contraseña.
- **Frontend (Vitest + MSW):** casos de uso con puertos falsos; adaptador con MSW (401 → `null`, 403 `email_not_verified`, 429 con espera); páginas de login, registro, verificación y reset; guardia redirige sin sesión; el envoltorio de `fetch` añade `X-CSRF-Token`. Test de arquitectura en verde.
- **E2E (Playwright):** registro → correo en Mailpit → confirmar → login → perfil → cerrar las demás sesiones → logout; "olvidé" → correo → reset → login. El E2E de la 0001 pasa a iniciar sesión con el usuario de desarrollo.

## 12. Criterios de aceptación

- [ ] Dado `SIGNUP_ENABLED=true`, cuando alguien se registra con un email nuevo, entonces recibe 202, llega a Mailpit un correo con enlace que caduca en 24 h y no puede iniciar sesión hasta confirmarlo (403 `email_not_verified`).
- [ ] Dado un email ya registrado, cuando alguien se registra con él, entonces la respuesta es idéntica a la de un email nuevo y al dueño le llega "ya tienes cuenta".
- [ ] Dado `SIGNUP_ENABLED=false`, cuando alguien se registra, entonces recibe 403 `signup_disabled`.
- [ ] Cuando la contraseña tiene menos de 10 caracteres, está en la lista de comunes o es igual al email, entonces 422 con el `code` correspondiente en el campo `password`.
- [ ] Dado un usuario confirmado, cuando inicia sesión, entonces recibe una cookie `HttpOnly` de sesión y una cookie CSRF, y `GET /me` devuelve su perfil.
- [ ] Cuando el email no existe o la contraseña es incorrecta, entonces 401 `invalid_credentials` con el mismo cuerpo.
- [ ] Tras 10 intentos fallidos de login para un email en 15 min, el siguiente recibe 429 con `Retry-After`, y la cuenta sigue accesible al terminar la ventana.
- [ ] Una petición que cambia datos sin `X-CSRF-Token` válido o con `Origin` ajeno recibe 403 `csrf_failed`.
- [ ] Una sesión sin uso durante 7 días o creada hace 30 días deja de valer (401).
- [ ] Al restablecer la contraseña con un enlace válido, todas las sesiones del usuario dejan de valer y el enlace no sirve una segunda vez.
- [ ] Al cambiar la contraseña desde el perfil, las demás sesiones dejan de valer y la actual sigue.
- [ ] El usuario ve sus sesiones activas y puede cerrar una o todas las demás; no puede tocar las de otro usuario (404).
- [ ] El usuario edita nombre, idioma y zona horaria; una zona horaria inválida da 422.
- [ ] La base de datos no contiene contraseñas, tokens de sesión ni tokens de correo en claro, y los logs no contienen emails, contraseñas, tokens ni cookies.
- [ ] Fuera de desarrollo no existe `DevAuthenticator`; en desarrollo `dev@omni.local` inicia sesión con `DEV_USER_PASSWORD`.
- [ ] Sin sesión, cualquier ruta del dashboard salvo las públicas lleva a `/login?redirect=…`.
- [ ] 20 registros simultáneos con el mismo email crean 1 usuario; 10 usos simultáneos del mismo token tienen 1 éxito.
- [ ] `make check` y `make test-int` en verde.

### Verificación (implementación, 2026-12-07)

| # | Criterio | Cómo se verifica |
|---|---|---|
| 1 | Registro → 202, correo con enlace de 24 h, sin login hasta confirmar | `TestSignup_EndToEndWithMailpit` (`internal/bootstrap`), `TestSignup_VerifyAndLogin`, `TestSessionAndTokenTimes`; E2E `auth.spec.ts` |
| 2 | Email existente: misma respuesta y correo "ya tienes cuenta" (o "elige tu contraseña" si no estaba confirmado) | `TestSignup_ExistingEmail`, `TestSignup_PreRegisteredEmailKeepsOwnersPassword`, `TestEnumeration_SameAnswers` |
| 3 | Registro desactivado → 403 `signup_disabled` | `TestSignup_DisabledByDefault` |
| 4 | Contraseña corta, común o igual al email → 422 en `password` | `TestValidatePassword`, `TestSignup_Rejections` |
| 5 | Login → cookie HttpOnly de sesión + CSRF; `GET /me` | `TestLogin_SetsCookies`, `TestDevUser_LoginAndMe` |
| 6 | Email inexistente o contraseña mala → 401 idéntico | `TestLogin_Failures`, `TestEnumeration_SameAnswers`, `TestEnumeration_LoginTiming` |
| 7 | 10 fallos en 15 min → 429 con `Retry-After` | `TestLoginRateLimit_PerEmail` (Valkey real), `TestLogin_RateLimited` |
| 8 | Sin token CSRF válido u `Origin` ajeno → 403 `csrf_failed` | `TestProtect`, `TestCSRF_LogoutWithoutTokenIsForbidden`, `TestCSRF_OtherSessionTokenAndForeignOrigin`, `TestPublicAuthRoute_CoversTheContract` |
| 9 | Sesión 7 días sin uso o 30 días → 401 | `TestAuthenticate_ExpiryAndTouch` |
| 10 | Reset revoca todas las sesiones; enlace de un uso | `TestResetPassword`, `TestResetPassword_Expired`, `TestConcurrent_ConsumeTokenOnce`; E2E `auth.spec.ts` |
| 11 | Cambio de contraseña revoca las demás, la actual sigue | `TestChangePassword`; `profile-page.test.tsx` |
| 12 | Ver y cerrar sesiones; las de otro usuario → 404 | `TestSessions_ListAndRevoke`; `profile-page.test.tsx`; E2E `auth.spec.ts` |
| 13 | Editar nombre, idioma, zona horaria; zona inválida → 422 | `TestUpdateProfile`; `profile-page.test.tsx` |
| 14 | Nada en claro en BD; logs sin PII | `TestLogin` (solo hash del token), `TestQueries_SessionLifecycle`, `TestLogin_LogsWithoutPII`, `TestSMTPSender_ErrorHasNoRecipient` |
| 15 | Sin `DevAuthenticator`; `dev@omni.local` solo en desarrollo | `TestDevUser_OnlyInDevelopment`, `TestEnsureDevUser`; E2E `me.spec.ts` |
| 16 | Sin sesión → `/login?redirect=…` | `login-flow.test.tsx`; E2E `me.spec.ts`, `auth.spec.ts` |
| 17 | 20 registros → 1 usuario; 10 usos del token → 1 éxito | `TestConcurrent_SignupSameEmail`, `TestConcurrent_VerifySameToken`, `TestConcurrent_ConsumeTokenOnce` |
| 18 | `make check` y `make test-int` en verde | Ejecutados en la rama; también `make test-race`, integración con `-race` y `make e2e` |

Desviaciones y hallazgos:
- La revisión encontró un bloqueo mutuo en el rehash con logins simultáneos: el rehash va en su propia transacción y un login cuyo hash cambió entre medias se comprueba una vez más (`TestConcurrent_LoginsWhileRehashing`). El test de carrera de T11 llevó a comparar el hash, no `password_changed_at` (plan §5).
- Los correos no incluyen el nombre que escribe quien se registra (texto de un posible atacante en correos de omni).
- `APP_PUBLIC_URL` debe ser `https` en producción (salvo loopback); la clave CSRF fija solo se usa en desarrollo.
- Registro sobre una cuenta sin confirmar: ahora envía el enlace de "elige tu contraseña" (§4, decisión de Diego tras la revisión; `TestSignup_ExistingEmail`, `TestSignup_PreRegisteredEmailKeepsOwnersPassword`).

## 13. Rollout

- Migración solo aditiva. El usuario de desarrollo existente se completa al arrancar.
- Al desplegar, el SaaS necesita `APP_PUBLIC_URL`, `AUTH_SECRET`, SMTP y `SIGNUP_ENABLED=true`; el proceso no arranca en producción sin `APP_PUBLIC_URL`, `AUTH_SECRET`, `SMTP_HOST` ni `SMTP_FROM`.
- Sin feature flag: hasta ahora no había login fuera de desarrollo.
- Se actualizan `.env.example`, `docs/guides/` de puesta en marcha y `docs/MULTITENANCY_SECURITY.md` §5.

## 14. Clarificaciones

Decisiones del interrogatorio (Diego aceptó todas las recomendaciones, 2026-12-06):
- P: ¿Quién puede registrarse? → R: Interruptor `SIGNUP_ENABLED` (encendido en el SaaS, apagado por defecto en instalaciones propias). El registro crea solo la persona; la empresa va en la 0004. (Diego, 2026-12-06)
- P: ¿Confirmar el email antes de entrar? → R: Sí, obligatorio; enlace de 24 h con reenvío. (Diego, 2026-12-06)
- P: ¿Cómo se envían los correos? → R: SMTP genérico (Mailpit en desarrollo), en segundo plano con River, en el idioma del navegador (es/en). (Diego, 2026-12-06)
- P: ¿Reglas de contraseña? → R: Mínimo 10 caracteres, sin reglas de composición, rechazar las 10.000 más comunes. (Diego, 2026-12-06)
- P: ¿Intentos fallidos? → R: Rate limit por IP y por email, sin bloquear la cuenta. (Diego, 2026-12-06)
- P: ¿Revelar si una cuenta existe? → R: No: mismas respuestas en login, registro, reenvío y "olvidé"; aviso por correo al dueño. (Diego, 2026-12-06)
- P: ¿Duración de la sesión? → R: 7 días sin uso y 30 días como máximo; guardadas en PostgreSQL. (Diego, 2026-12-06)
- P: ¿Sesiones activas? → R: Listar con navegador, IP y última actividad; cerrar una o todas las demás. (Diego, 2026-12-06)
- P: ¿Qué pasa al cambiar o recuperar la contraseña? → R: Recuperar cierra todas las sesiones; cambiar desde el perfil pide la actual y cierra las demás. Enlace de recuperación de 1 h y un solo uso. (Diego, 2026-12-06)
- P: ¿Qué trae el perfil? → R: Nombre, idioma y zona horaria; avatar y cambio de email después. (Diego, 2026-12-06)
- P: ¿Pantallas incluidas? → R: Sí, sencillas; la 0006 las integra en el diseño final. (Diego, 2026-12-06)
- P: ¿Usuario falso de desarrollo? → R: Se quita; `make dev` tiene un usuario de prueba con contraseña conocida solo en desarrollo. (Diego, 2026-12-06)
- P: ¿Estructura del frontend? → R: Módulos hexagonales como ocr-system (ADR-0036, PR #14), antes de esta spec. (Diego, 2026-12-06)
- Decididos por Claude sin objeción (2026-12-06): Argon2id con parámetros OWASP; CSRF por doble envío firmado + comprobación de `Origin`; tokens de correo y de sesión guardados solo como hash; limpieza diaria de sesiones y tokens caducados.

### Clarificaciones (2026-12-06)
- P: ¿Confirmar el email inicia sesión? → R: No: lleva al login (el enlace puede abrirse en otro dispositivo). (Diego, 2026-12-06)
- P: Registro con un email que existe pero sin confirmar → R: se reenvía el correo de confirmación, no "ya tienes cuenta". (Diego, 2026-12-06)
- P: ¿Zona horaria inicial? → R: La del navegador, enviada en el registro (`time_zone`); `UTC` si no es válida. (Diego, 2026-12-06)
- P: ¿Borrar cuentas nunca confirmadas? → R: No por ahora; el dueño real recupera el control con "olvidé mi contraseña". Se revisa con datos reales. (Diego, 2026-12-06)
- P: Instalación propia con `SIGNUP_ENABLED=false` antes de la 0004 → R: Se acepta que no pueda crear usuarios hasta la 0004 (primer admin). (Diego, 2026-12-06)

## 15. Preguntas abiertas
Ninguna.
