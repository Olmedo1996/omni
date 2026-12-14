# Google Workspace

> Necesitas: ser administrador de Google Workspace (o tener permiso para crear proyectos en Google Cloud) y ser administrador de la empresa en omni.
> Referencia: https://developers.google.com/identity/openid-connect/openid-connect

En omni el tipo **Google Workspace** ya sabe el issuer (`https://accounts.google.com`). Solo pide Client ID, Client secret y el dominio de Workspace.

## Paso 1 · Crear el cliente OAuth en Google Cloud

1. Entra en https://console.cloud.google.com con una cuenta de la empresa y crea un proyecto (por ejemplo «omni-sso»).
2. Menú → **APIs y servicios → Pantalla de consentimiento de OAuth** (en la consola nueva: **Google Auth Platform**).
   - Tipo de usuario / Público: **Interno**. Así solo pueden entrar cuentas de tu organización.
   - Nombre de la app: «Omni». Email de asistencia: el tuyo.
3. **Credenciales → Crear credenciales → ID de cliente de OAuth**.
   - Tipo de aplicación: **Aplicación web**.
   - **URIs de redireccionamiento autorizados**: pega la URL de redirección de omni (Ajustes → Inicio de sesión → URL de redirección).
4. Crear. Google muestra el **ID de cliente** y el **secreto del cliente**. Cópialos.

## Paso 2 · Conectarlo en omni

1. **Ajustes → Inicio de sesión → Añadir proveedor**, tipo **Google Workspace**.
2. Nombre en el botón: por ejemplo «Google».
3. Client ID y Client secret: los del paso 1.
4. **Dominio de Google Workspace**: el dominio principal de tu organización (por ejemplo `acme.com`). omni rechaza cuentas cuyo claim `hd` no sea ese dominio: sin él, cualquier cuenta de Google podría intentar entrar.
5. **Comprobar conexión → Probar inicio de sesión → Activar**.
6. Verifica el dominio en **Dominios** y elige los métodos (ver [README](README.md)).

## Limitaciones

- **Roles por grupo**: Google no incluye los grupos en el token de inicio de sesión. Todas las cuentas nuevas reciben el **rol por defecto**; cambia los roles a mano en Ajustes → Miembros.
- Si tu organización tiene varios dominios, verifica en omni cada dominio que usen los emails de tu gente. El claim `hd` es el dominio principal de la cuenta.
