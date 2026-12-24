# ADR-0050 · Passkeys: `go-webauthn/webauthn`, credenciales descubribles con verificación del usuario

**Estado:** Accepted · **Fecha:** 2026-12-24

## Contexto

La spec 0046 (segundo PR) agrega passkeys: entrar sin contraseña ni código, y usarlas como segundo paso. Verificar WebAuthn a mano es arriesgado: hay que leer CBOR, claves COSE de varios algoritmos, banderas del autenticador, el origen, el `rpId`, el desafío y el contador de firmas. Un error ahí abre cuentas. Go no trae WebAuthn en su librería estándar.

## Decisión

- **Librería:** `github.com/go-webauthn/webauthn` v0.18.2 (BSD-3, Go puro, sin cgo), la implementación de referencia en Go, usada por Authelia, Gitea y Ory. Hace las ceremonias de registro e inicio de sesión según la recomendación W3C nivel 3.
- **Dónde vive:** solo en un adaptador (`internal/modules/identity/adapters/webauthn`). La capa `app` ve un puerto con bytes (opciones, datos de la ceremonia, respuesta del navegador) y no importa la librería.
- **Ceremonias:** credenciales descubribles obligatorias, verificación del usuario (UV) obligatoria, atestación `none` (no se valida el fabricante, como hacen GitHub y Google), algoritmos ES256 y RS256 (más EdDSA, que la librería ya soporta).
- **Datos:** la credencial completa que devuelve la librería se guarda como JSON en `user_passkeys.record`, con el id, el contador y las banderas en columnas propias. El contador de la columna es el que vale: el registro se actualiza con `WHERE sign_count = $anterior`.
- **Desafíos:** los datos de la ceremonia se guardan en `webauthn_challenges` (5 minutos, un solo uso, consumidos con `DELETE … RETURNING`), nunca en la cookie ni en memoria del proceso, para que sirvan con varias réplicas.
- **Dominio:** el `rpId` es el host de `APP_PUBLIC_URL` y el único origen permitido es el del panel. Sin `APP_PUBLIC_URL` las passkeys no están disponibles.

## Alternativas consideradas

| Opción | Pros | Contras |
|---|---|---|
| Verificar WebAuthn a mano | Sin dependencia | Mucho código de seguridad delicado (CBOR, COSE, banderas) para mantener |
| `duo-labs/webauthn` | Histórico | Es el nombre anterior de la misma librería, ya sin mantenimiento |
| Un proveedor externo (Auth0, Hanko) | Sin código propio | Sale de la instalación propia; otra cuenta y otro costo; no encaja con omni autoalojado |
| Atestación directa con metadatos FIDO | Saber qué modelo de llave es | Descargar y validar el MDS, rechazar llaves válidas sin metadatos; no aporta a un panel de atención |

## Consecuencias

- Positivas: ceremonias probadas por muchos proyectos; el puerto deja cambiar de librería sin tocar los casos de uso.
- Negativas: una dependencia más con sus dependencias (CBOR, JWT para metadatos que no usamos); cambiar el dominio del panel invalida las passkeys existentes.
- Riesgos y mitigaciones: versión fija en `go.mod` y `govulncheck` en el CI; el contador que baja se rechaza y avisa por correo; la guía explica el cambio de dominio.

## Cómo se verifica

Pruebas de integración con un autenticador virtual escrito en la prueba (clave ES256, CBOR propio): agregar, entrar, segundo paso, contador que baja, UV ausente, origen equivocado. E2E con el autenticador virtual de Chromium.

## Referencias

- Spec 0046 §4, §5, §8 y §15.
- https://github.com/go-webauthn/webauthn
- https://www.w3.org/TR/webauthn-3/
