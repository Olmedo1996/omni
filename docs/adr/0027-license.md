# ADR-0027 · Licencia open source

**Estado:** Proposed (open source decidido; licencia concreta pendiente de confirmar por Diego) · **Fecha:** 2026-11-23

## Contexto
El proyecto será open source, se ofrecerá como SaaS por el autor y se instalará en empresas. Se quiere evitar que un tercero tome el código y lo venda como SaaS sin aportar nada.

## Decisión propuesta
- **Servidor y panel (`cmd/`, `internal/`, `web/apps/dashboard`)**: **AGPL-3.0**. Cualquiera puede usarlo, modificarlo y autoalojarlo; si alguien ofrece una versión modificada como servicio en red, debe publicar sus cambios. Uso interno en una empresa no obliga a nada extra.
- **Widget web y SDKs que los clientes incrustan en sus sitios (`web/apps/widget`, futuros SDKs)**: **MIT**, para que ninguna empresa tenga dudas legales al pegarlo en su web.
- **CLA (Contributor License Agreement)** para contribuciones externas (p. ej. CLA Assistant en GitHub). Mantiene la opción futura de ofrecer una licencia comercial o una edición enterprise (modelo open core) a empresas que no acepten AGPL.
- Añadir `LICENSE` (texto oficial de AGPL-3.0 desde gnu.org) en la raíz y `LICENSE` MIT en `web/apps/widget` al confirmar.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| MIT / Apache-2.0 | Máxima adopción, simple para empresas | Un competidor puede ofrecer tu producto como SaaS cerrado |
| AGPL-3.0 (elegida) | Protege el SaaS, sigue siendo OSI open source | Algunas grandes empresas tienen políticas contra AGPL (se resuelve con licencia comercial) |
| BSL / FSL (source-available) | Protección fuerte | No es open source según la OSI; peor percepción en la comunidad |

## Consecuencias
- Toda dependencia debe ser compatible con AGPL (MIT, BSD, Apache-2.0, MPL lo son). Revisar licencias en CI (p. ej. `go-licenses`, `license-checker`).
- No se copia código de otros productos de referencia; solo se reimplementa comportamiento.

## Cómo se verifica
Chequeo de licencias de dependencias en CI; `LICENSE` presente; CLA activo antes de aceptar la primera contribución externa.
