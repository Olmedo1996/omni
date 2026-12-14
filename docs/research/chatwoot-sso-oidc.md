# Cómo resuelve Chatwoot el inicio de sesión único (SSO)

> **Para la spec:** [0022 · Inicio de sesión con OIDC y SSO por empresa](../../specs/0022-oidc-sso/spec.md) · Fecha: **2026-12-14**
> **Versión de referencia:** Chatwoot `v4.20.3` (copia local de solo lectura). No se ha leído `enterprise/`: lo que se dice de SAML sale del esquema, las rutas, la API del panel y los textos de la interfaz, que están fuera de esa carpeta. No se copia código: se describe el comportamiento y se cita `ruta:línea @v4.20.3`.

## 1. Flujo observable

**Google (edición comunitaria).** Es el único proveedor externo de la edición libre, y es de toda la instalación, no de cada cuenta:

- Se configura con dos variables de entorno, el client id y el secret de Google (`config/initializers/omniauth.rb:6 @v4.20.3`). Ninguna pantalla permite a una empresa poner los suyos.
- La estrategia se declara con `provider_ignores_state: true` (`config/initializers/omniauth.rb:7 @v4.20.3`): el parámetro `state` de OAuth no se comprueba como protección contra CSRF; se usa para transportar a dónde volver (`app/controllers/devise_overrides/omniauth_callbacks_controller.rb:111 @v4.20.3`).
- En la vuelta, busca al usuario solo por el email que dice Google (`omniauth_callbacks_controller.rb:140-142 @v4.20.3`). Si existe, lo manda a la pantalla de login con un token de un solo uso `sso_auth_token` (`omniauth_callbacks_controller.rb:29-45 @v4.20.3`), que el login canjea por la sesión (`app/controllers/devise_overrides/sessions_controller.rb:13, 64-95 @v4.20.3`).
- Si no existe y el registro está abierto, **crea una cuenta nueva** con el nombre del dominio del email, siempre que el dominio no sea de un proveedor público (`omniauth_callbacks_controller.rb:65-78, 145-165 @v4.20.3`). Le pone una contraseña aleatoria y lo manda a fijar una contraseña (`omniauth_callbacks_controller.rb:76-78, 168-175 @v4.20.3`). Si el registro está cerrado, responde `no-account-found` (`omniauth_callbacks_controller.rb:66 @v4.20.3`).
- No hay forma de que un usuario de Google entre en una empresa existente sin invitación previa: Google solo sirve para entrar como uno mismo o para crear una cuenta propia.

**SAML (de pago, por cuenta).** Es la vía para que una empresa conecte su propio proveedor de identidad:

- Tabla `account_saml_settings` por cuenta: URL de SSO, certificado, entity id del servicio y del IdP, `role_mappings` en JSON y una URL de metadatos con la fecha de su último refresco (`db/schema.rb:31-42 @v4.20.3`).
- El panel muestra la URL de ACS y el entity id para copiarlos al IdP, y deja elegir entre una URL de metadatos o la configuración manual (URL, certificado PEM, entity id del IdP); también lista los atributos que espera (`app/javascript/dashboard/i18n/locale/en/settings.json:864-948 @v4.20.3`, `app/javascript/dashboard/api/samlSettings.js @v4.20.3`, ruta `config/routes.rb:155 @v4.20.3`).
- La pantalla de login tiene "Login via SSO": pide el **email de trabajo** para encontrar la organización (`app/javascript/dashboard/i18n/locale/en/login.json:27-40 @v4.20.3`, `config/routes.rb:549 @v4.20.3`).
- El usuario queda marcado con `provider: 'saml'` (`app/models/user.rb:24, 45, 68 @v4.20.3`). La instalación no deja desactivar SAML mientras haya usuarios que lo usan (`app/models/installation_config.rb:81-85 @v4.20.3`).

## 2. Modelo de datos

- Una sola tabla `users` con `provider` y `uid` para el login externo (índice único `uid + provider`) y el email **no único** (`app/models/user.rb:24, 45 @v4.20.3`; ver también [chatwoot-identity-auth](chatwoot-identity-auth.md)). Un usuario tiene un solo método de login a la vez.
- La configuración SAML cuelga de la cuenta; la de Google, de la instalación.
- No hay OIDC genérico por cuenta, ni SCIM, ni verificación de dominios en la edición comunitaria.

## 3. Garantías y fallos

- **Vincular por email sin más.** Google se toma como fuente de verdad del email. Con Google es razonable, pero el mismo patrón con un IdP que controla la empresa permitiría a esa empresa afirmar el email de otra persona.
- **Sin `state`.** El intercambio no está atado a la pestaña que lo empezó.
- **Desactivar usuarios.** Si la empresa borra a alguien en su IdP, ese usuario ya no puede volver a entrar por SSO, pero su sesión abierta sigue valiendo hasta que caduque o un administrador lo quite a mano.
- **Bloqueo.** No hay modo "solo SSO" visible en la edición comunitaria, así que tampoco protección contra quedarse fuera.

## 4. Qué haremos distinto en omni

| Tema | Chatwoot v4.20.3 | omni (spec 0022) |
|---|---|---|
| Proveedor propio de cada empresa | Solo SAML, de pago | OIDC genérico en el producto base, con plantillas para Google Workspace, Microsoft Entra ID, Keycloak y Okta |
| Varios proveedores | Uno por cuenta | Varios por empresa |
| Encontrar la empresa | Email de trabajo | Email de trabajo por **dominio verificado** (registro DNS), más un enlace directo por empresa |
| Vincular cuentas existentes | Por email, siempre | Solo si el dominio está verificado por esa empresa; si no, el usuario vincula desde su perfil tras entrar con su método actual |
| Alta de usuarios | Cuenta nueva por cada login de Google | Alta en la empresa en el primer login, con rol por defecto y mapeo de grupos opcional; no hace falta registrarse |
| Registro abierto | Global | Sigue global para crear empresas, pero un email de un dominio con SSO se manda al SSO y no se registra |
| Solo SSO | No visible en la edición libre | Por empresa, con protección contra quedarse fuera |
| CSRF | `state` ignorado | `state`, `nonce` y PKCE de un solo uso, guardados en PostgreSQL |
| Bajas en el IdP | Sesión sigue viva | Reautenticación periódica en empresas con solo SSO; SCIM más adelante |

## 5. Preguntas abiertas

Están en la §15 de la spec 0022, con la recomendación de cada una.
