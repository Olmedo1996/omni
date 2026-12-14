# Active Directory local

Active Directory (AD DS) no habla OpenID Connect por sí solo. omni no se conecta por LDAP directamente: usa uno de estos tres caminos, todos sin código nuevo en omni. Elige según lo que tu empresa ya tenga.

| Si tu empresa… | Camino | Esfuerzo |
|---|---|---|
| Ya tiene Microsoft 365 o sincroniza el AD con Entra (Entra Connect / Cloud Sync) | **Entra ID**: la gente entra con su cuenta del AD sincronizada. | Bajo. Sigue [MICROSOFT_ENTRA_ID.md](MICROSOFT_ENTRA_ID.md). |
| Tiene AD FS 2016 o posterior | **AD FS** como proveedor OIDC. | Medio. Abajo. |
| No tiene ninguno de los dos | **Keycloak federando el AD por LDAP**: Keycloak lee usuarios y grupos del AD y habla OIDC con omni. | Medio. Abajo. |

## Camino A · Keycloak con federación LDAP

> Referencia: https://www.keycloak.org/docs/latest/server_admin/#_ldap

1. Instala Keycloak en un servidor que llegue a un controlador de dominio (puerto 636 para LDAPS).
2. En el realm de la empresa: **User federation → Add LDAP providers**.
   - Vendor: **Active Directory**.
   - Connection URL: `ldaps://dc01.acme.local:636`.
   - Bind DN: una cuenta de servicio de solo lectura (por ejemplo `CN=svc-keycloak,OU=Servicios,DC=acme,DC=local`) y su contraseña.
   - Users DN: la OU donde está tu gente (por ejemplo `OU=Personas,DC=acme,DC=local`).
   - **Edit mode: READ_ONLY**. Así Keycloak nunca escribe en el AD.
   - **Test connection** y **Test authentication**, y guarda.
3. Pestaña **Mappers** del proveedor LDAP:
   - Comprueba que `email` lee el atributo `mail`.
   - Para roles por grupo: **Add mapper → group-ldap-mapper**, LDAP Groups DN con la OU de los grupos y Mode READ_ONLY.
4. En la configuración del proveedor LDAP enciende **Trust Email**. Sin eso, Keycloak marca los emails del AD como no verificados y omni no crea ni vincula las cuentas. El AD es la fuente de verdad de los emails de la empresa.
5. Sigue [KEYCLOAK.md](KEYCLOAK.md) desde el paso 1 para crear el cliente `omni` y conectarlo.
6. Si Keycloak solo está en la red interna, la instalación de omni necesita `OIDC_ALLOW_PRIVATE_NETWORK=true`.

Quien se da de baja en el AD deja de poder entrar en Keycloak y, por tanto, en omni.

## Camino B · AD FS (2016 o posterior)

> Referencia: https://learn.microsoft.com/windows-server/identity/ad-fs/development/enabling-openid-connect-with-ad-fs

1. **Administración de AD FS → Grupos de aplicaciones → Agregar grupo de aplicaciones**.
   - Plantilla: **Aplicación de servidor con acceso a una API web**. Nombre: «Omni».
   - Identificador de cliente: cópialo (Client ID en omni). URI de redirección: la URL de redirección de omni.
   - **Generar un secreto compartido** y cópialo (Client secret en omni).
   - API web: identificador igual al Client ID. Directiva de control de acceso: la que use tu empresa.
   - Permisos de la aplicación: marca `openid`, `email`, `profile` y **`allatclaims`** (hace que las reglas del paso 2 lleguen al ID token).
2. En la API web, **Reglas de transformación de emisión → Agregar regla → Enviar atributos LDAP como notificaciones**:
   - `E-Mail-Addresses` → `email`.
   - `Display-Name` → `name`.
   - Para roles por grupo: `Token-Groups - Unqualified Names` → `groups`.
3. En omni: tipo **Otro proveedor OIDC**, issuer `https://adfs.acme.com/adfs` (comprueba que coincide con el `issuer` de `https://adfs.acme.com/adfs/.well-known/openid-configuration`), Client ID y Client secret. Claim de grupos: `groups`.
4. **Comprobar conexión → Probar inicio de sesión → Activar**, verifica el dominio y elige los métodos (ver [README](README.md)).

Si AD FS solo está en la red interna, la instalación de omni necesita `OIDC_ALLOW_PRIVATE_NETWORK=true`.
