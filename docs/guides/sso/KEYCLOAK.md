# Keycloak

> Necesitas: ser administrador del realm en Keycloak y de la empresa en omni.
> Referencia: https://www.keycloak.org/docs/latest/server_admin/

En omni el tipo **Keycloak** arma el issuer con la URL base y el realm: `{URL base}/realms/{realm}`. Por ejemplo `https://sso.acme.com` y `acme` → `https://sso.acme.com/realms/acme`.

Keycloak también sirve de puente hacia un **Active Directory local**: ver [ACTIVE_DIRECTORY.md](ACTIVE_DIRECTORY.md).

## Paso 1 · Crear el cliente

1. Consola de administración → elige el realm de tu empresa (no uses `master` para tu gente).
2. **Clients → Create client**.
   - Client type: **OpenID Connect**. Client ID: `omni`. Siguiente.
   - **Client authentication: On**. Authentication flow: deja solo **Standard flow**. Siguiente.
   - **Valid redirect URIs**: pega la URL de redirección de omni. **Web origins**: déjalo vacío.
3. Guardar. Pestaña **Credentials** → copia el **Client secret**.

## Paso 2 · Grupos (opcional, para roles por grupo)

1. **Clients → omni → Client scopes → omni-dedicated → Configure a new mapper → Group Membership**.
2. Name: `groups`. Token Claim Name: `groups`. **Full group path: Off** (así llega `soporte` y no `/soporte`). **Add to ID token: On**.
3. En omni pon `groups` como **Claim de grupos** y crea reglas con los nombres de los grupos.

## Paso 3 · Las cuentas

Cada persona necesita **email** y **Email verified: On** en Keycloak. Con «email sin verificar», omni no crea ni vincula la cuenta.

## Paso 4 · Conectarlo en omni

1. **Ajustes → Inicio de sesión → Añadir proveedor**, tipo **Keycloak**.
2. URL base (sin `/realms/…`), realm, Client ID `omni` y el Client secret.
3. **Comprobar conexión → Probar inicio de sesión → Activar**, verifica el dominio y elige los métodos (ver [README](README.md)).

Si Keycloak solo es accesible en la red interna, la instalación de omni necesita `OIDC_ALLOW_PRIVATE_NETWORK=true`.

## Probar con un Keycloak real en local

1. Arranca Keycloak en modo desarrollo:
   ```bash
   docker run --rm -p 8081:8080 \
     -e KC_BOOTSTRAP_ADMIN_USERNAME=admin -e KC_BOOTSTRAP_ADMIN_PASSWORD=admin \
     quay.io/keycloak/keycloak:26.0 start-dev
   ```
2. Abre http://localhost:8081 (admin / admin), crea el realm `acme` y sigue los pasos 1 a 3. Crea una persona con email `beto@acme.test`, Email verified On, y una contraseña en **Credentials** (Temporary: Off).
3. En `.env` de omni: `OIDC_ALLOW_PRIVATE_NETWORK=true` (Keycloak está en localhost). En `APP_ENV=development` se aceptan emisores `http` y los dominios `.test` se verifican sin DNS.
4. En omni: tipo Keycloak, URL base `http://localhost:8081`, realm `acme`. Verifica el dominio `acme.test`, enciende el alta automática y entra como Beto desde `/login → Entrar con SSO`.
