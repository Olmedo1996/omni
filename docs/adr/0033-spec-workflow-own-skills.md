# ADR-0033 · Flujo de specs con skills propias (no adoptar GitHub Spec Kit por ahora)

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-30

## Contexto
El proyecto ya trabaja con Spec-Driven Development: `specs/NNNN-slug/{spec,plan,tasks}.md` y las skills `/spec`, `/plan-feature`, `/implement-task`, `/verify`, con `CLAUDE.md` + ADR como "constitución". GitHub Spec Kit (`specify-cli`, v1.0.0 publicada el 21/08/2026) ofrece lo mismo de forma genérica: `specify init --here --integration claude` crea `.specify/` (constitución en `.specify/memory/constitution.md`, scripts y plantillas) y skills en `.claude/skills/` (`/speckit.constitution`, `specify`, `clarify`, `plan`, `checklist`, `tasks`, `analyze`, `implement`, `converge`). Se evaluó si instalarlo.

## Decisión
No instalar Spec Kit por ahora. Mantener el flujo propio e incorporar sus dos ideas que faltaban como skills propias: `/clarify` (preguntas sobre ambigüedades antes de planificar) y `/analyze` (coherencia spec ↔ plan ↔ tareas ↔ ADR, solo lectura).

Encima, dos skills orquestadoras: `/iniciar-spec` (descubrimiento hasta tareas listas) e `/iniciar-impl NNNN` (validación e implementación). Para el interrogatorio y el TDD usan, si están instaladas, las skills de Matt Pocock (`grilling`, `domain-modeling`, `tdd`, MIT, plugin `mattpocock-skills`), con el mismo método escrito como alternativa.

Equivalencias con Spec Kit: `/speckit.constitution` = `CLAUDE.md` + ADR · `specify` = `/spec` · `clarify` = `/clarify` · `plan` + `tasks` = `/plan-feature` · `analyze` = `/analyze` · `implement` = `/implement-task` / `/iniciar-impl`.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Adoptar Spec Kit completo | Flujo estándar y documentado; actualizaciones de la comunidad; presets y extensiones | Duplica lo que ya existe (dos `/spec`, dos constituciones: `CLAUDE.md` + `.specify/memory/constitution.md`); añade Python/uv como dependencia; plantillas genéricas en inglés que no conocen nuestras reglas (tenant, idempotencia, `InsertTx`); los `upgrade` pueden bloquearse o sobrescribir archivos gestionados que personalicemos |
| Spec Kit con presets propios | Reutiliza el motor y conserva nuestras plantillas | Mantener presets es otra capa que aprender mientras se aprende Go y Claude Code; beneficio bajo para un solo desarrollador |
| **Skills propias + ideas de Spec Kit** (elegida) | Un solo flujo, en español, con las reglas del proyecto dentro de cada paso; sin dependencias nuevas | Sin actualizaciones automáticas de la comunidad; mantenemos nosotros las skills |

## Consecuencias
- Positivas: flujo único `/spec → /clarify → /plan-feature → /analyze → /implement-task → /verify`; `CLAUDE.md` y `docs/adr/` siguen siendo la única fuente de reglas.
- Negativas: si otro colaborador ya conoce Spec Kit, tendrá que aprender nuestros nombres (son equivalentes 1:1 en lo esencial).
- Reevaluar si: entra un equipo de varias personas, Spec Kit añade algo que no tengamos (p. ej. `converge` o checklists útiles), o mantener las skills empieza a costar.

## Cómo se verifica
Las specs de `specs/` tienen sección de clarificaciones y pasan `/analyze` con "Listo para implementar: sí" antes de la primera tarea.

## Referencias
- https://github.github.com/spec-kit/reference/overview.html
- https://github.github.com/spec-kit/upgrade.html
- https://github.github.com/spec-kit/history.html (consultadas 2026-11-30)
