# ADR-0046 · Librerías del canal de correo: IMAP, MIME, saneador de HTML y SMTP de pruebas

**Estado:** Accepted · **Fecha:** 2026-12-20

## Contexto

La spec 0035 conecta buzones por IMAP y SMTP. El envío ya tiene librería (`wneessen/go-mail`, spec 0003), pero leer IMAP, interpretar MIME y mostrar el HTML de un correo de un desconocido sin riesgo no se resuelven con la librería estándar: `net/mail` no recorre multiparte ni codificaciones de cabeceras de forma completa, y no hay cliente IMAP en Go estándar. Las pruebas necesitan además un servidor IMAP y SMTP en el mismo proceso, sin Docker (la integración local no tiene demonio).

## Decisión

- **IMAP:** `github.com/emersion/go-imap/v2` (cliente `imapclient`, y en pruebas y en `make email-fake` el servidor `imapserver` con `imapmemserver`).
- **MIME:** `github.com/emersion/go-message` (multiparte, codificaciones de transferencia y de cabeceras, juegos de caracteres).
- **Saneador de HTML:** `github.com/microcosm-cc/bluemonday`, con una política propia de lista blanca (sin scripts, formularios, `iframe`, `object`, `style` externos ni manejadores de eventos). En el navegador el HTML se muestra además en un iframe `sandbox` con una CSP que bloquea todo lo remoto salvo que el agente cargue las imágenes.
- **SMTP de pruebas:** `github.com/emersion/go-smtp` (solo su servidor, en pruebas y en el servidor falso).

## Alternativas consideradas

| Opción | Pros | Contras |
|---|---|---|
| `go-imap` v1 | Versión estable | Sin mantenimiento; API antigua; sin servidor en memoria moderno |
| Cliente IMAP propio | Sin dependencias | Protocolo extenso y con muchas variantes de servidor: riesgo alto |
| Sanear solo en el navegador (DOMPurify) | Menos código en Go | Más peso en el bundle; el HTML guardado seguiría siendo peligroso para otros consumidores |
| Mailpit para pruebas | Ya usado para avisos | Necesita Docker y no habla IMAP |

`go-imap/v2` sigue en beta, pero es la línea mantenida por su autor y la que usan los clientes Go activos; se fija la versión en `go.mod` y `govulncheck` corre en CI.

## Consecuencias

- Positivas: cliente y servidor IMAP de la misma librería, así las pruebas y el servidor falso hablan el protocolo real; HTML saneado en el servidor y aislado en el navegador.
- Negativas: cuatro módulos nuevos (y `go-sasl`, `gorilla/css` como dependencias indirectas).
- Riesgos: un cambio de API en la beta de `go-imap`. Mitigación: todo el uso está en `internal/modules/channels/email`, detrás de una interfaz pequeña.

## Cómo se verifica

- Pruebas de integración del canal contra el servidor IMAP/SMTP en memoria.
- Pruebas del saneador con una lista de ataques conocidos (scripts, `javascript:`, `onerror`, `srcdoc`, CSS con `url()`).
- `govulncheck ./...` en CI.

## Referencias

- Spec 0035 (`specs/0035-email-channel/spec.md`).
- ADR-0007 (módulos y dependencias), ADR-0028 (orden de canales).
