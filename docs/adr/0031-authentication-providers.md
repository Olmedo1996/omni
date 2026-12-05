# ADR-0031 · Autenticación multi-proveedor

**Estado:** Accepted en dirección (decidido por Diego, 2026-11-23); detalles de implementación Proposed · **Fecha:** 2026-11-23

## Contexto
Las empresas querrán entrar con su directorio (Active Directory / Microsoft Entra ID, Keycloak, Google Workspace, Okta), y los usuarios pequeños con email y contraseña.

## Decisión
El módulo `identity` separa **usuario** de **métodos de autenticación** (`auth_identities`: `local`, `oidc`, `saml`, `ldap`), configurables **por tenant** (`tenant_auth_providers`).

| Método | Cubre | Fase |
|---|---|---|
| Local (email + contraseña, Argon2id) + MFA TOTP | Todos | F1 (MFA en F4) |
| **OIDC** genérico | Keycloak, Microsoft Entra ID, Google, Okta, Auth0, Zitadel | F3, antes de la beta privada; Google y Keycloak como proveedores de referencia (spec 0000, 2026-12-05) |
| **SAML 2.0** | ADFS y SSO corporativo heredado | F5 |
| **LDAP / Active Directory** on-premise | Instalaciones self-hosted sin IdP moderno | F5 (o recomendar Keycloak como puente) |
| SCIM 2.0 (alta/baja automática de usuarios) | Enterprise | F5 |

Reglas:
- Tras autenticarse por cualquier método, se crea la misma **sesión de servidor** (ADR-0020).
- Usar librerías maduras (p. ej. `coreos/go-oidc` + `golang.org/x/oauth2` para OIDC; evaluar `crewjam/saml` para SAML) y validar todo según la especificación; no implementar criptografía propia.
- Un tenant puede **forzar SSO** (deshabilitar contraseñas locales) y mapear grupos del IdP a roles.
- Usuarios **globales**: un `user` puede pertenecer a varios tenants por membresía (spec 0000, decisión de Diego 2026-12-05). Añadir un proveedor OIDC es configuración del tenant, no código.
- Vincular cuentas por email solo si el IdP lo marca como verificado y el tenant lo permite.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Delegar todo a Keycloak embebido | Muchísimas funciones | Otro servicio pesado obligatorio, malo para self-hosted pequeño |
| SaaS de identidad (WorkOS/Auth0) | Rápido | Coste por usuario, dependencia externa, no sirve on-premise |
| Propio + OIDC/SAML con librerías (elegida) | Flexible y portable | Más trabajo y responsabilidad de seguridad |

## Cómo se verifica
Tests de integración contra Keycloak en Testcontainers (OIDC y SAML); tests de que un tenant con SSO forzado rechaza login local.
