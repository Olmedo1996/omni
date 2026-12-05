# ADR-0027 · Licencia open source

**Estado:** Proposed (open source confirmado por Diego el 2026-12-05; licencia concreta pendiente de su elección) · **Fecha:** 2026-11-23

## Contexto
El proyecto será open source, se ofrecerá como SaaS por el autor y se instalará en empresas. Se quiere evitar que un tercero tome el código y lo venda como SaaS cerrado sin aportar nada. El repositorio sigue **privado** hasta tener algo utilizable; la licencia se decide ahora para que todo el código nazca con ella, y se publica al hacer público el repo.

## En pocas palabras: AGPL frente a MIT
- **MIT**: "haz lo que quieras, pero mantén el aviso de copyright". Cualquiera (incluida una empresa competidora) puede coger el código, cerrarlo y venderlo como SaaS propio sin compartir nada. Máxima adopción, cero protección.
- **AGPL-3.0**: igual de libre para usar, modificar y autoalojar, pero si alguien **ofrece una versión modificada como servicio en red**, tiene que publicar sus cambios con la misma licencia. Una empresa que lo instala para uso interno no tiene obligaciones extra. Es lo que usan productos parecidos para proteger su SaaS sin dejar de ser open source según la OSI.

## Decisión propuesta (recomendación)
- **Servidor y panel (`cmd/`, `internal/`, `web/apps/dashboard`)**: **AGPL-3.0**.
- **Widget web y SDKs que los clientes incrustan en sus sitios (`web/apps/widget`, futuros SDKs)**: **MIT**, para que ninguna empresa dude al pegarlo en su web.
- **CLA (Contributor License Agreement)** antes de aceptar contribuciones externas (p. ej. CLA Assistant). Mantiene la opción de ofrecer una licencia comercial o edición enterprise a empresas que no acepten AGPL.
- `LICENSE` (texto oficial de AGPL-3.0 desde gnu.org) en la raíz y `LICENSE` MIT en `web/apps/widget` al aceptar esta ADR.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| MIT / Apache-2.0 | Máxima adopción, simple para empresas | Un competidor puede ofrecer tu producto como SaaS cerrado |
| AGPL-3.0 (recomendada) | Protege el SaaS, sigue siendo OSI open source | Algunas grandes empresas tienen políticas contra AGPL (se resuelve con licencia comercial) |
| BSL / FSL (source-available) | Protección fuerte | No es open source según la OSI; peor percepción en la comunidad |

## Consecuencias
- Toda dependencia debe ser compatible con AGPL (MIT, BSD, Apache-2.0, MPL lo son). Revisar licencias en CI (p. ej. `go-licenses`, `license-checker`).
- No se copia código de otros productos de referencia; solo se reimplementa comportamiento.

## Cómo se verifica
Chequeo de licencias de dependencias en CI; `LICENSE` presente; CLA activo antes de aceptar la primera contribución externa.
