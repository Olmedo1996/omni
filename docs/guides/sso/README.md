# Inicio de sesión por empresa (SSO con OIDC)

> Coste: **gratis** en omni. El proveedor puede cobrar según su plan.
> Estado en omni: spec 0022. Encendido en development y test, apagado en production hasta la beta privada (`SSO_ENABLED`).
> Estándares: OpenID Connect Core 1.0 y Discovery 1.0, OAuth 2.0 con PKCE (RFC 7636).

Cada empresa conecta **su propio** proveedor de identidad. Su gente entra con la cuenta de la empresa, sin registrarse ni recibir invitación, y quien deja de existir en el proveedor deja de entrar.

| Tu empresa usa… | Guía |
|---|---|
| Google Workspace | [GOOGLE_WORKSPACE.md](GOOGLE_WORKSPACE.md) |
| Microsoft 365 / Microsoft Entra ID (antes Azure AD) | [MICROSOFT_ENTRA_ID.md](MICROSOFT_ENTRA_ID.md) |
| Keycloak | [KEYCLOAK.md](KEYCLOAK.md) |
| Okta | [OKTA.md](OKTA.md) |
| Active Directory local (con o sin AD FS) | [ACTIVE_DIRECTORY.md](ACTIVE_DIRECTORY.md) |
| Otro proveedor OIDC (Authentik, Zitadel, JumpCloud, Auth0…) | Tipo «Otro proveedor OIDC»: solo pide el issuer. Sigue los pasos comunes de abajo. |

## Cómo funciona, en una pantalla

1. Un administrador va a **Ajustes → Inicio de sesión**.
2. Copia la **URL de redirección** que muestra omni y la registra en su proveedor.
3. **Añadir proveedor**: tipo, nombre del botón, los datos del emisor, Client ID y Client secret.
4. **Comprobar conexión**: omni lee `/.well-known/openid-configuration` y las claves públicas.
5. **Probar inicio de sesión**: el administrador entra una vez con el proveedor. Si funciona, el proveedor queda «Probado».
6. **Activar**: solo un proveedor probado se activa. Desde ese momento aparece en el login de la empresa.
7. **Dominios**: añade el dominio de email de la empresa (por ejemplo `acme.com`), publica el registro TXT que muestra omni y pulsa **Verificar**.
8. **Métodos y aprovisionamiento**: decide si se crean las cuentas en el primer inicio de sesión, el rol por defecto, los roles por grupo y si se exige SSO.

Para la gente de la empresa:
- En `/login` pulsan **Entrar con SSO**, escriben su email de trabajo y omni los lleva a su proveedor.
- La empresa tiene además un enlace directo: `/login/sso/{id de la empresa}`.
- Quien intente registrarse con un email de un dominio verificado recibe «Tu empresa inicia sesión con su propio proveedor: usa «Entrar con SSO»».
- Quien ya tenía cuenta con contraseña la vincula en **Ajustes → Perfil → Inicio de sesión con la empresa**.

## Reglas que conviene saber

- **El email solo se confía en dominios verificados.** Un proveedor puede afirmar cualquier email; omni solo crea o vincula cuentas cuyo dominio verificó esta empresa. Por eso el paso 7 es obligatorio para el alta automática.
- **Dominios públicos bloqueados**: gmail.com, outlook.com, hotmail.com, yahoo.com, icloud.com y similares no se pueden verificar.
- **Un dominio verificado pertenece a una sola empresa** en toda la instalación.
- **Roles por grupo**: el primer grupo de la lista que coincida decide el rol, y se vuelve a aplicar en cada inicio de sesión. Nunca quita el rol al último administrador.
- **Exigir SSO**: pide un proveedor activo y probado, un dominio verificado y que tú mismo hayas entrado con el proveedor (así no te quedas fuera). Los administradores conservan la contraseña salvo que marques «Exigirlo también a los administradores».
- **Duración de la sesión con SSO**: de 1 a 72 horas (12 por defecto). Con «Exigir SSO», al pasar ese tiempo hay que volver a entrar con el proveedor.
- **El client secret** se guarda cifrado y nunca se vuelve a mostrar. Para cambiarlo, edita el proveedor y pega uno nuevo; el proveedor vuelve a «Sin probar».

## Paso 0 · Probar en local sin proveedor real (proveedor falso)

Sirve para ver todo el flujo en dos minutos, sin cuentas ni túneles.

1. En `.env`: `OIDC_ALLOW_PRIVATE_NETWORK=true` (el proveedor falso vive en `127.0.0.1`). En `APP_ENV=development` el SSO ya está encendido, se aceptan emisores `http` y los dominios `.test` se verifican sin DNS.
2. En una terminal: `make sso-fake`. Escucha en `http://127.0.0.1:9097` e imprime el Client ID (`omni-dev`), el Client secret (`omni-dev-secret`) y las cuentas:
   - `ana@acme.test` (grupo `omni-admins`)
   - `beto@acme.test` (grupo `soporte`)
   - `caro@acme.test` (email sin verificar: no debe entrar)
   - `dani@otra.test` (dominio no verificado: no debe entrar)
3. En otra terminal: `make dev`, y entra con el usuario de desarrollo (`dev@omni.local`).
4. **Ajustes → Inicio de sesión → Añadir proveedor**: tipo «Otro proveedor OIDC», nombre «Acme SSO», issuer `http://127.0.0.1:9097`, Client ID `omni-dev`, Client secret `omni-dev-secret`.
5. **Comprobar conexión** → «Conexión correcta». **Probar inicio de sesión** → elige cualquier cuenta en la pantalla del proveedor falso → vuelves con «La prueba funcionó». **Activar**.
6. **Dominios**: añade `acme.test` y pulsa **Verificar**.
7. **Métodos**: marca «Crear la cuenta al primer inicio de sesión». Opcional: regla `omni-admins` → Administrador. **Guardar**.
8. En una ventana privada abre `http://localhost:5173/login` → **Entrar con SSO** → `beto@acme.test` → **Continuar con Acme SSO** → elige Beto. Entras en la bandeja de la empresa como Agente, sin registrarte.
9. Prueba los rechazos: Caro (email sin verificar) y Dani (dominio no verificado) vuelven a `/login` con el motivo.
10. Añade cuentas al vuelo:
    ```bash
    curl -X POST localhost:9097/_fake/users -d '{"sub":"u-eva","email":"eva@acme.test","email_verified":true,"name":"Eva"}'
    ```

El E2E (`make e2e`) recorre este mismo camino con Playwright.

## Variables de la instalación

| Variable | Por defecto | Para qué |
|---|---|---|
| `SSO_ENABLED` | `true` en development y test, `false` en production | Enciende la función. |
| `OIDC_ALLOW_PRIVATE_NETWORK` | `false` | Permite proveedores en la red interna o en loopback (un Keycloak o AD FS propio). Solo en instalaciones propias: abre un camino del servidor hacia la red interna. |
| `APP_PUBLIC_URL` | `http://localhost:5173` | La URL de redirección es `{APP_PUBLIC_URL}/api/v1/auth/sso/callback`. |

## Si algo falla

| Lo que ve la persona | Motivo habitual |
|---|---|
| «No encontramos un inicio de sesión con SSO para ese email» | El dominio no está verificado o el proveedor no está activo. |
| El proveedor dice que la URL de redirección no coincide | Copia la URL exacta de Ajustes → Inicio de sesión (incluido `http`/`https` y el puerto). |
| «Tu empresa no tiene una cuenta para ti en Omni» (`not_provisioned`) | El alta automática está apagada y no hay invitación, el email no es de un dominio verificado, o «Solo dejar entrar a quien esté en un grupo con rol» está activo y no tiene grupo. |
| «Ya tienes una cuenta con ese email…» (`account_link_required`) | Existe una cuenta con ese email que no es de un dominio verificado por la empresa. Entra con contraseña y vincúlala en el perfil. |
| «El proveedor de tu empresa no responde ahora» (`provider_unavailable`) | El issuer no responde, o es una dirección interna sin `OIDC_ALLOW_PRIVATE_NETWORK=true`. |
| «Esa cuenta del proveedor ya está vinculada a otra persona» (`link_taken`) | Otra cuenta de omni ya usa esa identidad del proveedor. |
| «Comprobar conexión» falla | El issuer no es exacto: tiene que coincidir carácter a carácter con el `issuer` de `/.well-known/openid-configuration`. |
