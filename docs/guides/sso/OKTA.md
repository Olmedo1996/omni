# Okta

> Necesitas: ser administrador de Okta y de la empresa en omni.
> Referencia: https://developer.okta.com/docs/guides/sign-into-web-app-redirect/

En omni el tipo **Okta** usa la **URL base** como issuer:
- `https://tuempresa.okta.com` para el servidor de autorización de la organización (lo habitual).
- `https://tuempresa.okta.com/oauth2/default` si usas un servidor de autorización propio.

## Paso 1 · Crear la aplicación

1. Consola de administración de Okta → **Applications → Applications → Create App Integration**.
2. **OIDC - OpenID Connect** y **Web Application**. Siguiente.
3. Nombre: «Omni». Grant type: deja **Authorization Code**.
4. **Sign-in redirect URIs**: pega la URL de redirección de omni.
5. **Assignments**: elige quién puede entrar (todo el mundo o unos grupos).
6. Guardar. En **General** copia el **Client ID** y el **Client secret**.

## Paso 2 · Grupos (opcional, para roles por grupo)

1. En la aplicación, pestaña **Sign On → OpenID Connect ID Token → Edit**.
2. **Groups claim type**: Filter. **Groups claim filter**: nombre `groups`, «Matches regex» `.*` (o un filtro más estrecho, por ejemplo `^omni-`).
3. En omni pon `groups` como **Claim de grupos** y crea reglas con los nombres de los grupos de Okta.

## Paso 3 · Conectarlo en omni

1. **Ajustes → Inicio de sesión → Añadir proveedor**, tipo **Okta**.
2. URL base, Client ID y Client secret.
3. **Comprobar conexión → Probar inicio de sesión → Activar**, verifica el dominio y elige los métodos (ver [README](README.md)).
