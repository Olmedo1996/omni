# 0022 · Inicio de sesión con OIDC y SSO por empresa

**Estado:** Approved (Diego aprobó las 7 recomendaciones de §15 el 2026-12-14) · **Módulo dueño:** sso (proveedores, dominios, ajustes y el flujo OIDC); cambios en identity (identidades y sesiones), tenancy (alta de miembros y roles) y web · **Depende de:** 0003, 0004, 0005, 0006, 0008 (credcrypt) · **Fecha:** 2026-12-14

> Backlog: línea 0020 `auth-oidc` de la [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs). La carpeta usa el siguiente número libre (0020 y 0021 son WhatsApp y Telegram). Entra antes de la beta privada (H3).
> Referencias: [ADR-0031](../../docs/adr/0031-authentication-providers.md) (proveedores de autenticación), [ADR-0037](../../docs/adr/0037-tenant-root-and-user-scoped-reads.md), [ADR-0040](../../docs/adr/0040-encrypted-provider-credentials.md), [MULTITENANCY_SECURITY](../../docs/MULTITENANCY_SECURITY.md), JOURNEYS D7, [chatwoot-sso-oidc](../../docs/research/chatwoot-sso-oidc.md) (cómo lo resuelve Chatwoot v4.20.3), [chatwoot-identity-auth](../../docs/research/chatwoot-identity-auth.md). Estándares: OpenID Connect Core 1.0 y Discovery 1.0, OAuth 2.0 con PKCE (RFC 7636). Solo comportamiento; no se copia código de Chatwoot.

## 1. Problema

Hoy solo se entra con email y contraseña, y cada persona tiene que registrarse o ser invitada. Una empresa que ya gestiona a su gente en Google Workspace, Microsoft Entra ID (antes Azure AD), Active Directory o Keycloak quiere que sus empleados entren con la cuenta de la empresa, sin registrarse ni recordar otra contraseña, y que quien se va de la empresa deje de entrar.

Chatwoot solo ofrece Google para toda la instalación y deja el proveedor propio de cada empresa (SAML) en la edición de pago ([chatwoot-sso-oidc](../../docs/research/chatwoot-sso-oidc.md) §1). En omni es parte del producto base.

## 2. Objetivos / No objetivos

**Objetivos**
- El administrador de una empresa conecta uno o varios proveedores **OIDC** desde Ajustes, con plantillas para Google Workspace, Microsoft Entra ID, Keycloak y Okta, y un "OIDC genérico" para cualquier otro (Authentik, Zitadel, JumpCloud, Auth0, AD FS…). Añadir un proveedor es solo configuración.
- Active Directory local entra por uno de estos caminos, sin código nuevo: Entra ID sincronizado con Entra Connect, AD FS 2016 o posterior (habla OIDC) o Keycloak federando el AD por LDAP. La guía lo explica.
- La empresa verifica sus **dominios de email** con un registro DNS. Con eso, quien escribe su email de trabajo en el login va al proveedor de su empresa.
- **Sin registro** para la gente de la empresa: el primer login por SSO crea el usuario y su membresía con un rol por defecto. Si el registro abierto está activado, un email de un dominio con SSO no se registra con contraseña: se le manda al SSO.
- El administrador decide los métodos de su empresa: email y contraseña sí o no, y **solo SSO**, con protección para no quedarse fuera.
- Mapeo opcional de grupos del proveedor a roles de omni.
- Quien deja de existir en el proveedor pierde el acceso en un plazo acotado (reautenticación periódica), sin esperar a SCIM.

**No objetivos**
- SAML, login directo contra LDAP/AD y SCIM: fase F5 del ADR-0031, cada uno con su spec.
- Login con Google "personal" para toda la instalación como el de Chatwoot (cualquiera con cuenta de Google): no es lo que pidió Diego y abre registro sin control. Si hace falta, será otra spec.
- MFA propio de omni (spec 0033). El MFA de quien entra por SSO lo exige su proveedor.
- Cerrar sesión en el proveedor (RP-initiated logout) y logout por canal trasero: más adelante.
- Proveedores OAuth que no son OIDC (GitHub, por ejemplo).

## 3. Actores, tenant y permisos

- **Administrador de la empresa** (`admin`): configura proveedores, dominios, aprovisionamiento y métodos. Permiso nuevo `auth_settings.manage`, solo `admin`. Un `supervisor` o `agent` ve "Lo gestiona tu administrador".
- **Miembro**: entra por SSO o con contraseña según lo que permita su empresa.
- **Persona nueva de un dominio verificado**: entra por SSO y queda dada de alta, sin registro.
- **Operador de la instalación**: decide con variables de entorno si los proveedores pueden estar en la red interna (`OIDC_ALLOW_PRIVATE_NETWORK`) y mantiene `SIGNUP_ENABLED` para crear empresas nuevas.
- Los usuarios son globales (un email, varias empresas, spec 0003/0004). La configuración de SSO es **de cada empresa** (`tenant_id` en todas las tablas nuevas, RLS). El tenant del login sale del intento de login guardado en el servidor, nunca de lo que vuelve en la URL.

## 4. Flujos

### Principal: configurar SSO (administrador)
1. Ajustes → Seguridad → **Inicio de sesión**. Ve los métodos activos, sus proveedores y sus dominios.
2. **Añadir proveedor**: elige la plantilla. La plantilla pide lo mínimo y arma el emisor (issuer):
   - Google Workspace: dominio de la empresa → emisor `https://accounts.google.com`, y se exige que el claim `hd` sea un dominio verificado de la empresa.
   - Microsoft Entra ID: ID del directorio (tenant ID) → emisor `https://login.microsoftonline.com/{id}/v2.0`. No se acepta `common` ni `organizations`.
   - Keycloak: URL base y realm → emisor `{url}/realms/{realm}`.
   - Okta: dominio de Okta → emisor `https://{dominio}` (o el authorization server que indique).
   - OIDC genérico: emisor tal cual.
   Además: nombre para el botón, client ID, client secret, scopes (por defecto `openid email profile`) y, opcional, el claim de grupos.
3. omni muestra la **URL de redirección** para copiarla en el proveedor: `{APP_PUBLIC_URL}/api/v1/auth/sso/callback`.
4. **Probar conexión**: lee el documento de discovery y las claves (fuera de toda transacción) y muestra qué encontró o el error en palabras claras.
5. **Probar inicio de sesión**: el administrador hace un login real con ese proveedor. Si funciona, el proveedor queda "probado" y su sesión actual queda autenticada por él. Sin una prueba correcta el proveedor no se puede activar.
6. **Dominios**: añade `empresa.com`; omni muestra un registro TXT `omni-verification=<token>` y el botón **Verificar**. Los dominios de correo público (gmail.com, outlook.com…) no se aceptan.
7. **Aprovisionamiento**: "Crear usuarios automáticamente al entrar" (sí por defecto), rol por defecto (`agent`), mapeo de grupos → rol (opcional).
8. **Métodos**: interruptor "Email y contraseña" (encendido) y "Solo SSO". Encender "Solo SSO" exige un proveedor activo y probado, al menos un dominio verificado y que la sesión del administrador que lo enciende venga de ese SSO.

### Principal: entrar por SSO (empleado)
1. En `/login` pulsa **Entrar con SSO** y escribe su email de trabajo (o abre el enlace directo de su empresa, `/login/sso/{código}`).
2. omni busca el dominio entre los verificados. Si su empresa tiene un proveedor, lo manda allí; si tiene varios, le deja elegir. Si el dominio no tiene SSO, responde lo mismo que para un dominio desconocido ("Tu empresa no tiene inicio de sesión único configurado") sin revelar si existe.
3. omni guarda un **intento de login** (empresa, proveedor, `state`, `nonce`, verificador PKCE, a dónde volver, caduca en 10 minutos) y redirige al proveedor.
4. El proveedor autentica (con su contraseña, MFA, Windows Hello… lo que la empresa tenga) y vuelve al callback con `code` y `state`.
5. omni consume el intento (un solo uso), cambia el `code` por tokens fuera de la transacción, valida el ID token (firma, emisor, audiencia, caducidad, `nonce`) y lee `sub`, `email`, `email_verified`, `name` y grupos.
6. Resuelve el usuario (§5.3), crea la sesión con `auth_method = 'oidc'`, el proveedor y la empresa activa, y entra en la bandeja de esa empresa.

### Alternativos y de fallo
- **Primer login, usuario nuevo, dominio verificado, alta automática encendida**: se crea el usuario (email confirmado), su identidad OIDC y la membresía con el rol por defecto o el del mapeo. No pasa por registro ni invitación.
- **Alta automática apagada**: entra solo quien ya es miembro o tiene una invitación pendiente para ese email. Los demás ven "Pide acceso a tu administrador".
- **El email ya existe en omni (otra empresa o registro propio)**: si el dominio está verificado por esta empresa y el proveedor no dice `email_verified: false`, se vincula la identidad al usuario existente. Si no, no se vincula: se le pide entrar con su método actual y vincular el SSO desde su perfil (§5.3).
- **Registro con un email de un dominio con SSO**: el formulario de registro responde "Tu empresa usa inicio de sesión único" y ofrece el botón de SSO. No crea usuario ni manda correo.
- **Login con contraseña en una empresa "Solo SSO"**: la contraseña sigue siendo válida para el usuario (puede tener otras empresas), pero al activar esa empresa omni responde `sso_required` y redirige a su SSO.
- **El proveedor niega el acceso o la persona cancela**: vuelve a `/login` con un mensaje genérico; el intento queda consumido.
- **`state` desconocido, caducado o ya usado; `nonce` distinto; token mal firmado**: error genérico, auditoría y métrica. No se crea nada.
- **El proveedor no responde o devuelve 5xx**: "No pudimos contactar con el proveedor de tu empresa. Prueba de nuevo." Sin reintentos automáticos en el callback.
- **El administrador cambia el emisor de un proveedor con identidades vinculadas**: no se permite (409). Se crea un proveedor nuevo y se desactiva el viejo.
- **El administrador intenta apagar el último proveedor, o desverificar el último dominio, con "Solo SSO" encendido**: 409 `would_lock_out`.
- **Un dominio verificado por otra empresa**: no se puede verificar (409 `domain_taken`). Un dominio solo puede estar verificado en una empresa.

## 5. Reglas de negocio e invariantes

### 5.1 Proveedores
- Hasta 5 proveedores por empresa. Cada uno tiene estado `draft`, `active` o `disabled`; solo `active` aparece en el login. Pasar a `active` exige una prueba de login correcta.
- El client secret se cifra con credcrypt (ADR-0040), con AAD de empresa, fila y propósito `oidc_client_secret`. La API nunca lo devuelve, solo "configurado" y la fecha de cambio.
- El emisor debe ser `https`. En `APP_ENV=development` se permite `http`. Las direcciones privadas, de loopback y link-local se rechazan al resolver el host salvo con `OIDC_ALLOW_PRIVATE_NETWORK=true` (por ejemplo, un Keycloak interno en una instalación propia). La comprobación se hace al conectar, no solo al guardar.
- El emisor de un proveedor con identidades vinculadas no cambia (ver §4).
- Las claves del proveedor (JWKS) se cachean en memoria del proceso y se refrescan cuando llega un `kid` desconocido, con un mínimo de un minuto entre refrescos.

### 5.2 Dominios
- Un dominio se guarda en minúsculas y en su forma ASCII (punycode). Único entre los dominios **verificados** de toda la instalación.
- Verificación por registro TXT en el dominio exacto. La consulta DNS se hace fuera de la transacción; la verificación se guarda con `verified_at`. Se puede volver a comprobar; si el TXT desaparece, el dominio sigue verificado (no se reverifica en segundo plano en esta spec).
- Lista de dominios públicos bloqueados en el código (gmail.com, googlemail.com, outlook.com, hotmail.com, live.com, yahoo.com, icloud.com, proton.me, protonmail.com, gmx.com, aol.com, yandex.com, mail.com y similares).

### 5.3 A quién pertenece un login
Orden de resolución en el callback, todo dentro de una transacción con la empresa del intento:
1. Si ya hay una identidad `(proveedor, sub)`, ese es el usuario. Se actualizan nombre y email mostrados solo si cambiaron (el email del usuario global no se cambia desde el SSO).
2. Si no, el email del token se normaliza. Se vincula a un usuario existente con ese email solo si su dominio está **verificado por esta empresa** y `email_verified` no es `false`. Para Google Workspace además `hd` debe ser ese dominio.
3. Si no existe usuario con ese email y el dominio está verificado por esta empresa y el alta automática está encendida (o hay invitación pendiente), se crea el usuario con el email confirmado.
4. En cualquier otro caso se rechaza: `account_link_required` si el usuario existe, `not_provisioned` si no.

El motivo: los usuarios son globales. Una empresa que controla su proveedor podría afirmar cualquier email; solo puede afirmar los de sus dominios verificados. Así nunca entra en la cuenta de alguien de otra empresa ni "ocupa" un email ajeno.

**Vincular desde el perfil**: un usuario que entró con su método actual pulsa "Vincular con el SSO de {empresa}" y hace el login en el proveedor. Como demostró ser dueño de los dos, se vincula aunque el dominio no esté verificado.

### 5.4 Membresía y roles
- La membresía se crea con el rol por defecto. Con mapeo de grupos encendido, el rol sale del primer grupo que coincide (orden de la lista; `admin` antes que `supervisor` antes que `agent`), y se vuelve a aplicar en cada login por SSO.
- El mapeo nunca quita el rol al último administrador (regla de la spec 0004). En ese caso conserva el rol y queda en auditoría.
- Sin grupo que coincida y con mapeo en modo "exigir grupo", no entra (`not_provisioned`).

### 5.5 Métodos de la empresa y sesiones
- `password_login_enabled` (sí por defecto) y `sso_only` (no por defecto) en los ajustes de la empresa. "Solo SSO" implica que la contraseña no sirve **para esta empresa**; el usuario la sigue teniendo para las suyas.
- Una sesión guarda `auth_method` (`local` u `oidc`), el proveedor y `authenticated_at`. Si la empresa activa es "Solo SSO", la sesión solo vale para ella si viene de un proveedor de esa misma empresa y `authenticated_at` está dentro de la duración máxima (12 horas por defecto, configurable de 1 a 72). Si no, la API responde 403 `sso_required` con el enlace del SSO y la web redirige.
- Recuperación (pregunta 2 de §15): los administradores conservan el acceso con contraseña aunque la empresa sea "Solo SSO", salvo que se encienda "Exigir SSO también a administradores".
- Apagar "Email y contraseña" sin "Solo SSO" oculta el formulario de contraseña en el enlace de la empresa y rechaza contraseñas en esa empresa igual que "Solo SSO".

### 5.6 Registro
- `SIGNUP_ENABLED` sigue siendo de la instalación y sirve para crear empresas nuevas.
- Un email cuyo dominio está verificado por una empresa con un proveedor activo no se registra con contraseña: el registro responde que use el SSO. Esto se decide antes de mirar si el email existe, así no revela cuentas.
- La gente de esas empresas no necesita registrarse ni invitación: el primer login crea su cuenta.

### 5.7 Bajas
- Quien ya no existe en el proveedor no puede volver a entrar por SSO.
- En empresas "Solo SSO", la duración máxima de la sesión (§5.5) acota cuánto le dura una sesión abierta.
- El administrador puede quitar al miembro a mano (spec 0004) y eso cierra sus sesiones en la empresa.
- SCIM (baja inmediata desde el proveedor) queda para F5.

## 6. Concurrencia e idempotencia
- **Intento de login de un solo uso**: `DELETE … WHERE state_hash = $1 AND expires_at > now() RETURNING …`. Dos callbacks con el mismo `state` (doble clic, recarga): uno consume, el otro recibe error genérico.
- **Primer login simultáneo del mismo usuario** (dos pestañas): `users` con email único y `INSERT … ON CONFLICT DO NOTHING` + relectura; `auth_identities` con `UNIQUE(provider_id, subject)` y `ON CONFLICT`; membresía con su clave única. Las dos acaban en el mismo usuario y la misma membresía.
- **Dos empresas verifican el mismo dominio**: índice único parcial sobre `domain WHERE verified_at IS NOT NULL`; la segunda recibe `domain_taken`.
- **Cambios de configuración**: `version` en la fila del proveedor y en los ajustes de la empresa (409 `version_conflict`). Encender "Solo SSO" bloquea la fila de la empresa (`FOR UPDATE`) y comprueba en la misma transacción que hay proveedor activo y dominio verificado; apagar el último proveedor o dominio hace la misma comprobación con el mismo bloqueo.
- **Mapeo de roles y último administrador**: el cambio de rol por SSO usa el mismo bloqueo de la empresa que la spec 0004 (`lockForAdminChange`).
- **Red fuera de las transacciones**: discovery, JWKS, intercambio de `code` y DNS se hacen antes o después, nunca dentro.

## 7. Contratos

API (OpenAPI, prefijo `/api/v1`):

| Método y ruta | Qué hace | Errores |
|---|---|---|
| `POST /auth/sso/discover` | Email → proveedores de su empresa (nombre y enlace de inicio). Respuesta igual para dominio sin SSO o desconocido | 422, 429 |
| `GET /auth/sso/start?provider_id=…&next=…` | Crea el intento y redirige (302) al proveedor. `next` solo rutas internas | 404, 429 |
| `GET /auth/sso/callback` | Consume el intento, crea la sesión y redirige a la web | redirección a `/login?error=…` |
| `GET /auth/sso/tenants/{tenant_id}` y `/login/sso/{tenant_id}` (web) | Enlace directo de la empresa: sus proveedores activos | |
| `GET/PUT /tenant/auth-settings` | Métodos de la empresa, duración máxima, aprovisionamiento | 403, 409 `would_lock_out`, 409 `version_conflict`, 422 |
| `GET/POST /tenant/auth-providers`, `GET/PATCH/DELETE /tenant/auth-providers/{id}` | Proveedores (sin secret en las respuestas) | 403, 409 `issuer_locked`, 409 `would_lock_out`, 422 |
| `POST /tenant/auth-providers/{id}/check` | Probar conexión (discovery y claves) | 422 con el motivo |
| `POST /tenant/auth-providers/{id}/test-login` | Prueba de login del administrador: devuelve `redirect_url` (POST por CSRF) | 403, 404 |
| `GET/POST /tenant/auth-domains`, `POST /tenant/auth-domains/{id}/verify`, `DELETE …/{id}` | Dominios | 409 `domain_taken`, 409 `would_lock_out`, 422 `public_domain` |
| `GET /me/sso-links`, `POST /me/sso-links/{provider_id}` | Proveedores de la empresa activa y si estoy vinculado; vincular devuelve `redirect_url` | 403 sin empresa activa, 409 |

- `POST /auth/signup` gana el error 409 `sso_required` (con el enlace) para dominios con SSO.
- Cualquier ruta de empresa puede responder 403 `sso_required` con `meta.start_url` = `/login/sso/{tenant_id}`; la web redirige ahí.
- Vueltas a la web: la prueba de login vuelve a `/settings/security/sign-in?tested=1`, la vinculación a `/settings/profile?sso_linked=1`; si fallan, a la misma página con `?sso_error={código}`.
- Errores del callback hacia la web: `sso_failed`, `account_link_required`, `not_provisioned`, `provider_unavailable`. Ninguno revela si el email existe.

Eventos de auditoría (sin tokens, sin claims completos): `auth.sso_login` (resultado, empresa, proveedor), `auth.sso_user_provisioned`, `auth.sso_identity_linked`, `tenant.auth_provider_changed`, `tenant.auth_domain_verified`, `tenant.auth_settings_changed`, `tenant.member_role_mapped`.

Realtime: ninguno nuevo. Si "Solo SSO" se enciende, las sesiones que dejan de valer reciben `sso_required` en su siguiente petición.

## 8. Datos

Migración nueva (las fusionadas no se tocan):

- `tenant_auth_providers`: `id`, `tenant_id`, `kind` (`google_workspace`, `entra_id`, `keycloak`, `okta`, `oidc`), `display_name`, `issuer`, `client_id`, `client_secret_sealed` (bytea, credcrypt), `scopes`, `groups_claim`, `status` (`draft`, `active`, `disabled`), `tested_at`, `version`, fechas, `created_by`. RLS por `tenant_id`. Único `(tenant_id, display_name)`.
- `tenant_auth_domains`: `id`, `tenant_id`, `domain`, `verification_token_hash`, `verified_at`, fechas. Único `(tenant_id, domain)`. RLS por `tenant_id`.
- `sso_domain_routes` (global, sin RLS): `domain` (PK), `route_tenant_id`, `domain_id`. Es la lectura dominio → empresa del login; su clave primaria hace que un dominio verificado sea de una sola empresa. La columna no se llama `tenant_id` porque ese nombre queda para las tablas con RLS (como `users.active_tenant_id`).
- `tenant_auth_settings` (una fila por empresa, versión inicial 1): `password_login_enabled`, `sso_only`, `sso_applies_to_admins`, `sso_session_max_hours`, `auto_provision`, `default_role`, `role_mapping` (jsonb: lista ordenada `{grupo, rol}`), `require_group`, `version`.
- `sso_login_attempts`: `state_hash` (PK), `tenant_id`, `provider_id`, `nonce_hash`, `pkce_verifier_sealed`, `next_path`, `purpose` (`login`, `test`, `link`), `user_id` (para `test` y `link`), `expires_at`. Limpieza por job de River cada hora.
- `auth_identities`: `provider` admite `'oidc'`; nueva columna `sso_provider_id` (FK); únicos `(sso_provider_id, subject)` y `(user_id, sso_provider_id)` para OIDC. Un usuario puede tener varias identidades OIDC (una por proveedor).
- `sessions`: `auth_method` admite `'oidc'`; nuevas `auth_tenant_id` y `auth_provider_id` (`authenticated_at` es la fecha de creación de la sesión).

Retención: los intentos caducan a los 10 minutos y se borran; las identidades se borran con el usuario; los proveedores desactivados se conservan mientras tengan identidades.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (tabla/campo @ v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Login externo | `users.provider` + `users.uid`, uno por usuario | `auth_identities` con varias identidades por usuario | Un usuario global puede estar en varias empresas con proveedores distintos |
| Proveedor por empresa | `account_saml_settings` (solo SAML, de pago) | `tenant_auth_providers` (OIDC, base) | Lo pidió Diego y es el estándar que cubren Google, Entra, Keycloak y Okta |
| Roles desde el IdP | `account_saml_settings.role_mappings` | `role_mapping` ordenado, con protección del último admin | Evita dejar la empresa sin administrador |
| Encontrar la empresa | Email de trabajo | Dominio **verificado** por DNS | Que una empresa no pueda reclamar emails ajenos |
| Google | Variables de entorno de la instalación | Plantilla por empresa con `hd` | Cada empresa usa su Workspace |

## 9. UX
- **Login**: debajo del formulario, botón secundario "Entrar con SSO" → campo "Email de trabajo" → "Continuar". Si hay varios proveedores, botones con su nombre. El enlace `/login/sso/{código}` muestra directamente los botones de esa empresa y, si permite contraseña, el formulario debajo.
- **Registro**: al escribir un email de un dominio con SSO y enviar, mensaje "Tu empresa usa inicio de sesión único" con el botón.
- **Ajustes → Seguridad → Inicio de sesión** (solo `admin`), en el estilo de libredesk: tres bloques (Métodos, Proveedores, Dominios) y Aprovisionamiento. El alta de proveedor es un panel lateral con la plantilla elegida, la URL de redirección con botón Copiar, "Probar conexión" y "Probar inicio de sesión". Los interruptores peligrosos ("Solo SSO", "Exigir SSO también a administradores") piden confirmación y explican qué pasará.
- Estados: cargando, vacío ("Aún no conectaste ningún proveedor"), error del proveedor con el motivo en palabras claras, sin conexión. Todo en español e inglés (spec 0006) y accesible (axe).
- **Perfil**: "Métodos de inicio de sesión" lista las identidades vinculadas y permite vincular el SSO de cada empresa.

## 10. Observabilidad y auditoría
- Métricas: `omni_sso_logins_total{result}`, `omni_sso_provider_errors_total{kind}` (discovery, token, jwks), `omni_sso_provisioned_total`, duración del intercambio con el proveedor.
- Logs sin tokens, `code`, secret, claims ni email completo (dominio sí). El `sub` se registra cifrado con la clave de logs, como las IP (spec 0003).
- Spans en discovery, intercambio de `code` y verificación del token.
- Auditoría: los eventos de §7, en el registro de seguridad existente.

## 11. Tests
- **Unitarios**: plantillas → emisor; validación de emisor (https, red privada); resolución de §5.3 con todas sus ramas; mapeo de roles; dominios públicos; normalización de dominios.
- **Integración** (`-tags=integration`): proveedor OIDC falso (`internal/modules/sso/ssotest`) en un servidor de pruebas, con claves de firma propias (ver §14). Login completo, alta automática, vinculación, rechazo por dominio no verificado, `nonce` cambiado, `state` reutilizado, token caducado, cambio de claves del proveedor.
- **Concurrencia**: dos callbacks con el mismo `state`; dos primeros logins del mismo usuario; dos empresas verificando el mismo dominio; apagar el último proveedor mientras otro enciende "Solo SSO".
- **Aislamiento de tenant** (`tests/isolation`): las tablas nuevas se declaran; una empresa no lee ni cambia proveedores, dominios ni intentos de otra; un token de un proveedor de la empresa A no abre sesión en la B; `sso_required` de la empresa A no afecta a la B del mismo usuario.
- **E2E**: con un proveedor OIDC falso (`cmd/fakeoidc`) que firma tokens con una clave de prueba: el administrador conecta el proveedor, verifica el dominio (DNS falso en el modo de desarrollo), un empleado nuevo entra sin registrarse y aterriza en la bandeja; "Solo SSO" redirige el login con contraseña.

## 12. Criterios de aceptación
- [ ] Dado un administrador, cuando conecta Keycloak, Google Workspace, Entra ID u Okta con la plantilla y la prueba de login pasa, entonces el proveedor aparece en el login de su empresa.
- [ ] Dado un dominio verificado y alta automática, cuando una persona nueva entra por SSO, entonces queda creada con el rol por defecto y entra en la bandeja sin registrarse.
- [ ] Dado un email de un dominio con SSO, cuando intenta registrarse con contraseña, entonces se le manda al SSO y no se crea nada.
- [ ] Dado un email existente de otra empresa y un dominio no verificado por esta, cuando el proveedor afirma ese email, entonces no se vincula ni se entra en esa cuenta.
- [ ] Dada una empresa "Solo SSO", cuando alguien entra con contraseña y la activa, entonces recibe `sso_required` y va al SSO; sus otras empresas no cambian.
- [ ] Dado "Solo SSO" encendido, cuando el administrador intenta apagar el último proveedor activo, entonces recibe `would_lock_out`.
- [ ] Dado un `state` usado, cuando el callback llega otra vez, entonces se rechaza sin crear sesión.
- [ ] El client secret no aparece en ninguna respuesta, log ni evento.
- [ ] `make check` y la suite de aislamiento pasan.

## 13. Rollout
- Feature flag de instalación `SSO_ENABLED` (encendido en desarrollo, apagado por defecto en producción hasta la beta privada).
- Migración aditiva: las sesiones y las identidades existentes siguen siendo `local`.
- Guías nuevas: `docs/guides/sso/` con una página por proveedor (Google Workspace, Entra ID, Keycloak, Okta, AD FS y AD con Keycloak) con los pasos y capturas del lado del proveedor.
- Prueba local: `make sso-fake` levanta el proveedor falso (`cmd/fakeoidc`). La guía de Keycloak explica cómo probar con un Keycloak real en Docker.
- Dependencias: `github.com/coreos/go-oidc/v3` y `golang.org/x/oauth2`, ya aceptadas en el ADR-0031.

## 14. Clarificaciones
- P: ¿Qué significa "hasta podría desactivar la suscripción"? → R (Diego, 2026-12-14): el registro. Si una empresa ya tiene sus usuarios, nadie de ella necesita registrarse. Recogido en §5.6 y en el alta automática (§5.3).
- P: ¿Qué proveedores? → R (Diego, 2026-12-14): Active Directory, Keycloak, Google, Microsoft "o algo así"; la idea es que a una empresa le sea fácil conectar a sus usuarios. Recogido en §2 (plantillas y caminos para AD).
- Implementación (2026-12-15): el flujo vive en un módulo propio `sso`, que llama a identity y tenancy por sus paquetes raíz; así identity no depende de proveedores de empresa.
- Implementación (2026-12-15): en lugar de Keycloak en Testcontainers, la integración y el E2E usan un proveedor OIDC falso con claves de firma reales (discovery, JWKS, PKCE, `nonce`, grupos y cuentas a medida). Cubre las mismas ramas sin traer una imagen de Keycloak al CI. Las reglas de desarrollo (emisor `http`, dominios `.test` sin DNS) solo las enciende `APP_ENV=development` o los tests.

## 15. Preguntas abiertas (decididas el 2026-12-14 con la recomendación)

Diego aprobó las 7 recomendaciones tal como están el 2026-12-14 ("Apruebo los 7").

1. **Verificar dominios por DNS.** Recomendación: sí, obligatorio para encontrar la empresa por email, crear usuarios y vincular cuentas existentes (§5.3). Alternativa: dominios declarados sin verificar, más cómodo pero permite a una empresa apoderarse de emails ajenos.
2. **Acceso de recuperación de los administradores en "Solo SSO".** Recomendación: los administradores conservan la contraseña por defecto, con un interruptor para exigirles SSO también. Alternativa: SSO para todos sin excepción, con riesgo de quedarse fuera si el proveedor falla.
3. **Mapeo de grupos a roles en esta spec.** Recomendación: sí, opcional y aplicado en cada login, sin quitar nunca al último administrador. Alternativa: dejarlo para F5 y asignar roles a mano.
4. **Varios proveedores por empresa.** Recomendación: sí, hasta 5 (por ejemplo, Entra para la plantilla y Google para externos). Alternativa: uno solo, algo más simple en pantalla.
5. **Duración máxima de la sesión en empresas "Solo SSO".** Recomendación: 12 horas, configurable de 1 a 72. Es lo que acota cuánto conserva el acceso alguien dado de baja en el proveedor hasta que llegue SCIM.
6. **Proveedores en la red interna** (por ejemplo, un Keycloak o AD FS solo accesible dentro de la empresa). Recomendación: bloqueado por defecto y permitido con `OIDC_ALLOW_PRIVATE_NETWORK=true` en instalaciones propias, para evitar que el servidor sirva de puente a la red interna.
7. **Bajas inmediatas (SCIM).** Recomendación: fuera de esta spec; hasta entonces, reautenticación periódica y baja manual. Alternativa: adelantar SCIM, que añade una API completa de usuarios y grupos.
