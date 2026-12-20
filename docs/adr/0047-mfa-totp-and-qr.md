# ADR-0047 · Inicio de sesión en dos pasos: TOTP propio y QR dibujado en el servidor

**Estado:** Accepted · **Fecha:** 2026-12-20

## Contexto

La spec 0036 agrega el inicio de sesión en dos pasos con una app autenticadora. Hacen falta dos cosas: calcular y verificar los códigos de 6 dígitos (TOTP, RFC 6238) y mostrar el secreto como código QR para escanearlo. El bundle inicial del panel está en 249,3 KB de 250 KB, así que una librería de QR en el navegador obligaría a cargarla de forma diferida y sumaría peso a una pantalla que se usa una vez.

## Decisión

- **TOTP con la biblioteca estándar de Go** (`crypto/hmac`, `crypto/sha1`, `encoding/base32`), en `internal/modules/identity/domain/mfa.go`: 6 dígitos, pasos de 30 segundos, un paso de tolerancia a cada lado, comparación de tiempo constante. Se prueba contra los vectores del apéndice B del RFC 6238.
- **QR con `rsc.io/qr`** (BSD, de los autores de Go, sin dependencias), dibujado en el servidor como un SVG de un solo `path`, en `internal/modules/identity/adapters/qr`. El navegador lo muestra como imagen (`data:image/svg+xml`), nunca como HTML.

## Alternativas consideradas

| Opción | Pros | Contras |
|---|---|---|
| `github.com/pquerna/otp` | TOTP y QR en una librería | Trae dependencias para algo de ~40 líneas; el QR lo genera con otra librería igual |
| QR en el navegador (`qrcode`, `qr-code-styling`) | Sin código en Go | Más peso en el panel; carga diferida extra |
| Servicio externo de QR | Nada que mantener | Le daría el secreto a un tercero: descartado |
| Solo la clave en texto | Sin dependencias | Peor experiencia: hay que tipear 32 caracteres |

`rsc.io/qr` no recibe cambios desde 2018: el formato QR no cambia y la librería es pequeña. Se fija la versión en `go.mod` y `govulncheck` corre en CI.

## Consecuencias

- Positivas: sin peso nuevo en el panel; el secreto nunca sale del servidor salvo hacia la persona; el cálculo de los códigos queda a la vista y probado.
- Negativas: una dependencia nueva, pequeña y sin mantenimiento activo.
- Riesgos: un error en el TOTP propio. Mitigación: vectores del RFC en las pruebas unitarias y una prueba de integración que inicia sesión con un código calculado como lo hace una app.

## Cómo se verifica

- `go test ./internal/modules/identity/domain/ -run TOTP` (vectores del RFC 6238).
- `go test ./internal/modules/identity/adapters/qr/`.
- Pruebas de integración de la spec 0036 (activar, iniciar sesión con el código).

## Referencias

- Spec 0036 §15 pregunta 2.
- RFC 6238 (TOTP) y RFC 4226 (HOTP).
