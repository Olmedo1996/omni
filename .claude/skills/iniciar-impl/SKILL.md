---
name: iniciar-impl
description: Valida e implementa una spec aprobada (specs/NNNN-*) tarea por tarea con TDD, verificación, revisión y PR. Retoma donde se quedó si hay tareas hechas. Usar cuando el usuario pide implementar la spec NNNN.
argument-hint: <número de spec, p.ej. 0003>
disable-model-invocation: true
---
Spec: $ARGUMENTS

Muestra en qué paso estás (`Paso N/6`). Respeta las reglas no negociables de `CLAUDE.md` en cada tarea.

## Paso 1/6 · Validar que se puede empezar
1. Localiza `specs/$ARGUMENTS-*/`. Debe tener `spec.md` con `**Estado:** Approved`, `plan.md` y `tasks.md`. Si falta algo, para y sugiere `/iniciar-spec`.
2. Comprueba dependencias: las specs de las que depende están `Implemented`; las ADR que cita están Accepted (si alguna está Proposed, pregunta antes de seguir).
3. Ejecuta `/analyze specs/$ARGUMENTS-…`. Si no da "Listo para implementar: sí", para y muestra los hallazgos.
4. Comprueba el entorno: `git status` limpio, `make infra-up` en marcha, y `make check` en verde **antes** de tocar nada (así sabes que lo que falle después es tuyo).

## Paso 2/6 · Rama y orden
1. Rama: `git switch -c feat/NNNN-slug` (mismo slug que la carpeta de la spec) desde `main` actualizado (si ya existe porque se está retomando, cámbiate a ella).
2. Lee `tasks.md` y calcula la **frontera**: tareas `[estado: todo]` cuyas dependencias están `done`. Muestra el orden previsto y qué tareas podrían ir en paralelo.
3. Por defecto se hacen **en serie**. Si el usuario lo pide, las tareas paralelizables pueden ir en worktrees separados con subagentes (`go-backend` / `frontend`), y se integran en la rama de la feature al terminar cada una.

## Paso 3/6 · Implementar cada tarea de la frontera
Para cada tarea, aplica `/implement-task specs/$ARGUMENTS-… <n>` con estas reglas añadidas:
- **TDD**: si la skill `tdd` está disponible (plugin de Matt Pocock: `mattpocock-skills:tdd`), úsala. Si no: test que falla → ejecútalo y comprueba que falla por la razón correcta → mínimo código para pasarlo → refactor. Obligatorio en idempotencia, concurrencia y transiciones de estado (`/concurrency-test`).
- Tests de comportamiento externo (caso de uso, handler, adaptador), no de detalles internos.
- Si la tarea toca BD: `/db-migration`. Si toca un canal: sigue `/new-channel`.
- Al terminar la tarea: `make check` en verde, `[estado: done]` en `tasks.md`, un commit por tarea (Conventional Commits, **sin Co-Authored-By**).
- Si algo de la spec resulta imposible o ambiguo, **para y pregunta**. No improvises funcionalidad no pedida; si hace falta cambiar la spec, se cambia la spec primero.
- Recalcula la frontera y sigue. Cada 2–3 tareas, si el contexto está muy lleno, haz un resumen del estado en `tasks.md` y sugiere `/clear` + `/iniciar-impl $ARGUMENTS` para retomar.

## Paso 4/6 · Verificación completa
`/verify` + `make test-int` + `make test-race`. Si toca frontend con flujo visible: `make e2e`. Comprueba cada criterio de aceptación de la spec y marca cuáles se verifican con qué test.

## Paso 5/6 · Revisión
1. Subagente `reviewer` sobre el diff completo de la rama; corrige lo confirmado.
2. `/security-review` si toca auth, webhooks, permisos, adjuntos o datos de otro tenant.
3. Actualiza docs afectados (`docs/`, `docs/channels/CAPABILITIES.md`, contratos) y pon la spec en `**Estado:** Implemented`.

## Paso 6/6 · PR
1. Pregunta antes de hacer push. Después abre el PR con `.github/pull_request_template.md`, enlazando la spec y las tareas. Título: `feat(<modulo>): <qué hace> (spec NNNN)`.
2. Informa con el formato de `CLAUDE.md` (resumen, archivos, decisiones, tests con resultado exacto, riesgos, pendientes).
