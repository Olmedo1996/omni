# Microsoft Entra ID (Microsoft 365, antes Azure AD)

> Necesitas: un rol de Entra que pueda registrar aplicaciones (por ejemplo «Administrador de aplicaciones») y ser administrador de la empresa en omni.
> Referencia: https://learn.microsoft.com/entra/identity-platform/v2-protocols-oidc

En omni el tipo **Microsoft Entra ID** arma el issuer con tu ID de directorio: `https://login.microsoftonline.com/{id de directorio}/v2.0`. No se aceptan `common`, `organizations` ni `consumers`: el proveedor tiene que ser tu directorio.

## Paso 1 · Registrar la aplicación

1. Entra en https://entra.microsoft.com → **Identidad → Aplicaciones → Registros de aplicaciones → Nuevo registro**.
2. Nombre: «Omni».
3. Tipos de cuenta admitidos: **Solo las cuentas de este directorio organizativo (inquilino único)**.
4. URI de redirección: plataforma **Web**, pega la URL de redirección de omni.
5. Registrar. En **Información general** copia:
   - **Id. de aplicación (cliente)** → Client ID en omni.
   - **Id. de directorio (inquilino)** → ID de directorio en omni.

## Paso 2 · Crear el secreto

1. **Certificados y secretos → Secretos de cliente → Nuevo secreto de cliente**. Elige la caducidad.
2. Copia la columna **Valor** (no el «Id. de secreto»). Solo se muestra una vez.
3. Apunta la fecha de caducidad: cuando caduque, nadie podrá entrar hasta que pegues uno nuevo en omni (Editar proveedor → Client secret).

## Paso 3 · Que el token traiga el email y los grupos

1. **Configuración del token → Agregar notificación opcional → Id → `email`**. Acepta el permiso de Microsoft Graph que propone.
   - Cada persona necesita tener el atributo **correo** relleno en Entra (o en el AD sincronizado). Sin email, omni no puede crear la cuenta.
2. Opcional, para roles por grupo: **Agregar notificación de grupos → Grupos de seguridad** (o «Grupos asignados a la aplicación», recomendado si la gente pertenece a muchos grupos).
   - Entra envía el **Id. de objeto** de cada grupo, no su nombre. En omni, en **Roles por grupo**, escribe ese Id. de objeto (lo ves en Grupos → el grupo → Información general).
   - En omni pon «groups» como **Claim de grupos**.
   - Si una persona está en más de 200 grupos, Entra no los incluye en el token. Usa «Grupos asignados a la aplicación» para evitarlo.

## Paso 4 · Conectarlo en omni

1. **Ajustes → Inicio de sesión → Añadir proveedor**, tipo **Microsoft Entra ID**.
2. Nombre en el botón: por ejemplo «Microsoft».
3. ID de directorio, Client ID y Client secret de los pasos 1 y 2. Claim de grupos: `groups` si hiciste el paso 3.2.
4. **Comprobar conexión → Probar inicio de sesión → Activar**, verifica el dominio y elige los métodos (ver [README](README.md)).

## Opcional · Limitar quién puede entrar

En **Aplicaciones empresariales → Omni → Propiedades**, pon **¿Se requiere asignación?** en Sí y asigna personas o grupos en **Usuarios y grupos**. El resto del directorio recibe un error de Microsoft antes de llegar a omni.
