# Playbook de desarrollo

> El manual de uso diario. Responde a una sola pregunta: **¿qué toca ahora y cómo lo hago?**
> Puedes decirle a Claude: *"Según docs/guides/PLAYBOOK_DESARROLLO.md, ¿qué toca ahora?"* y Claude debe aplicar la [sección 2](#2-qué-toca-ahora-cómo-lo-decide-claude) y contestar con el siguiente paso concreto y el comando exacto.
>
> Este documento **no repite** el detalle de otros: instalación en [LOCAL_SETUP.md](LOCAL_SETUP.md), fases en [06_ROADMAP_FASES.md](../plan/06_ROADMAP_FASES.md), configuración de Claude Code en [05_GUIA_CLAUDE_CODE.md](../plan/05_GUIA_CLAUDE_CODE.md), estrategia de specs en [NEXT_STEPS.md](NEXT_STEPS.md). Aquí está el orden y el "cómo se usa".

---

## 1. El ciclo en una imagen

```text
 ┌─────────────── una vez por proyecto ───────────────┐
 │ Entorno → Decisiones (ADR) → Investigación → Mapa  │
 └────────────────────────────────────────────────────┘
                          │
                          ▼
 ┌──────────── por cada feature (spec) ────────────────────────────────────────┐
 │ /iniciar-spec <idea>                         /iniciar-impl NNNN             │
 │  investigar → interrogatorio → spec          validar → rama → tarea a tarea │
 │  → clarify → 🚦 apruebas → plan → analyze  →  (TDD, commit por tarea)       │
 │  rama docs/…  + PR de la spec                 → verify → review → PR        │
 └─────────────────────────────────────────────────────────────────────────────┘
                          │  merge
                          ▼
                 siguiente spec del backlog (máx. 1–2 aprobadas por delante)
```

Tres reglas que no cambian:
1. **Nada de código sin spec aprobada** (salvo cambios triviales).
2. **Una spec = una sesión de descubrimiento; una implementación = una sesión nueva** (`/clear` entre medias).
3. **Una tarea no está hecha si `make check` falla.**

---

## 2. ¿Qué toca ahora? (cómo lo decide Claude)

El estado del proyecto **se lee del repositorio**, no de la memoria de nadie. Claude recorre esta tabla de arriba abajo y se para en la **primera fila cuya comprobación falle**: ese es el siguiente paso.

| # | Comprobación | Cómo se comprueba | Si falla, toca… |
|---|---|---|---|
| 1 | Entorno listo | `make doctor` → `0 errores`; `make infra-ps` con postgres/valkey/s3/mailpit `Up` | [LOCAL_SETUP.md](LOCAL_SETUP.md) o `make infra-up` |
| 2 | Referencia de Chatwoot | `echo $CHATWOOT_REF_DIR` apunta a una carpeta con `db/schema.rb` | `make chatwoot-ref` y reiniciar Claude |
| 3 | Rama de trabajo sin terminar | `git status`, `git branch --no-merged main`, `gh pr list --author @me` | Terminar o cerrar lo empezado antes de abrir otra cosa (§6 "retomar") |
| 4 | Decisiones pendientes | `docs/adr/README.md`: ADR en `Proposed` que afectan a lo siguiente | `/adr` para revisarlas una a una (§3.2) |
| 5 | Investigación base | Existen `docs/research/chatwoot-features.md`, `chatwoot-issues.md`, `chatwoot-data-model.md` | §3.3 |
| 6 | Vocabulario y journeys | Existen `docs/GLOSSARY.md` y `docs/JOURNEYS.md` | §3.4 |
| 7 | Modelo de dominio | `docs/DOMAIN_MODEL.md` describe entidades y relaciones de omni (no solo prosa) | §3.4 |
| 8 | Alcance del MVP | `specs/0000-mvp-scope/spec.md` con `**Estado:** Approved` y backlog de specs | `/iniciar-spec alcance del MVP` (§3.5) |
| 9 | Spec en curso | Alguna `specs/NNNN-*/spec.md` en `Draft` | Continuar `/iniciar-spec` desde el paso donde quedó (§4) |
| 10 | Spec lista sin implementar | Alguna spec `Approved` con `tasks.md` con tareas `[estado: todo]` | `/iniciar-impl NNNN` (§5) |
| 11 | Backlog | Siguiente línea del backlog de `specs/0000-mvp-scope/spec.md` sin carpeta en `specs/` | `/iniciar-spec <esa línea>` |
| 12 | Fase terminada | Criterio de salida de la fase actual en [06_ROADMAP_FASES.md](../plan/06_ROADMAP_FASES.md) | Pasar a la siguiente fase |

Formato de respuesta que se espera de Claude:

```text
Estado: fila N (<comprobación>) — <qué encontró, con ruta>
Siguiente paso: <una frase>
Comando: <comando o prompt exacto>
Después: <lo que viene a continuación>
```

> Si dos cosas pueden ir en paralelo (por ejemplo, investigar mientras decides ADRs), Claude lo dice, pero recomienda una.

---

## 3. Fase 0 paso a paso (antes del primer código)

### 3.1 Entorno · hecho el 04/12/2026
`make bootstrap`, `make doctor` (27 ok, 0 errores), `make infra-up`. En Omarchy/Arch **no se usa** `scripts/setup/linux.sh` (es para Ubuntu/Debian con `apt`); los requisitos del sistema ya estaban instalados.

### 3.2 Decisiones (ADR)
Casi todas las ADR están en `Proposed`. `/iniciar-impl` se para si una spec cita una ADR que no está `Accepted`, así que conviene cerrarlas **antes** de la primera implementación.

- Prompt: *"Repasa conmigo las ADR en Proposed de docs/adr/README.md, de una en una, empezando por 0029, 0030, 0027 y 0033. Para cada una: resumen en 5 líneas, riesgo de aceptarla, tu recomendación. Cuando diga 'acepto', cambia su estado y el índice."*
- Las 0001–0025 suelen poder aceptarse en bloque tras una lectura rápida; pide a Claude *"lista las ADR 0001–0025 cuya decisión tenga alternativas reales que deba mirar yo"*.
- Resultado: commit en rama `docs/adr-accept-batch` + PR.

### 3.3 Investigación (tareas 0.3–0.5 del roadmap)
Cada una en una sesión limpia. Todas terminan en `docs/research/` y en un PR de docs.

| Entregable | Prompt |
|---|---|
| `docs/research/chatwoot-data-model.md` | *"/chatwoot-ref modelo de datos completo (db/schema.rb): tablas, relaciones, índices y constraints agrupados por módulo, con lo que haríamos distinto en omni"* |
| `docs/research/chatwoot-features.md` | *"Usa el subagente researcher con /chatwoot-ref para el inventario funcional de Chatwoot por módulo, priorizado MVP / después / nunca"* |
| `docs/research/chatwoot-issues.md` | *"researcher: issues de GitHub de Chatwoot sobre duplicados, asignación, automatizaciones y rendimiento, con enlaces y el problema de fondo de cada uno"* |
| Principios de UX | Tus capturas y notas en `docs/research/private/` (no se sube a git) → *"actualiza docs/design/UX_PRINCIPLES.md con principios propios a partir de mis notas privadas, sin citar productos concretos"* |

### 3.4 Vocabulario y modelo
- *"Crea docs/GLOSSARY.md y docs/JOURNEYS.md (agente, supervisor, admin, cliente final) a partir de docs/ y docs/research/"*
- *"Actualiza docs/DOMAIN_MODEL.md con el modelo de omni a nivel de entidades y relaciones (sin columnas definitivas), marcando qué mejora respecto a Chatwoot"*

### 3.5 Spec 0000 · alcance del MVP
`/iniciar-spec alcance del MVP: backlog ordenado de specs con dependencias y qué queda fuera`
No detalla features: produce la **lista de specs** (una línea cada una), que es lo que la fila 11 de la tabla usa para saber qué viene después.

### 3.6 Spec 0001 · walking skeleton (tarea 0.12)
`/iniciar-spec walking skeleton: cmd/omni con /healthz, una migración, GET /me desde OpenAPI generado, pantalla React con el cliente Orval, CI verde` → `/iniciar-impl 0001`.
Es la primera vez que hay código Go: a partir de aquí `make check` deja de decir "sin código Go todavía".

---

## 4. Escribir una spec: `/iniciar-spec`

**Cuándo:** la fila 9 u 11 de la tabla. **Dónde:** `claude` en la raíz del repo, sesión nueva.

| Paso | Qué pasa | Qué haces tú |
|---|---|---|
| 1 Contexto | Claude lee roadmap, dominio, ADR y specs existentes; puede proponer dividir la idea | Elegir qué parte va primero si la divide |
| 2 Investigación | Subagente `researcher` + `/chatwoot-ref` → `docs/research/` | Nada (sigue con preguntas en paralelo) |
| 3 Interrogatorio | Preguntas numeradas por rondas, cada una con recomendación | Contestar. "sí" acepta la recomendación |
| 🚦 Puerta 1 | Resumen de lo acordado | Confirmar "entendimiento compartido" |
| 4–5 Spec + clarify | `specs/NNNN-slug/spec.md` y hasta 5 preguntas más | Contestar |
| 🚦 Puerta 2 | Te pide leer la spec | **Leerla de verdad** y decir "aprobada" (pasa a `Approved`) |
| 6–7 Plan + análisis | `plan.md`, `tasks.md`, revisión del `architect`, `/analyze` hasta "Listo para implementar: sí" | Revisar el número y tamaño de las tareas |
| 8 Cierre | Commit en `spec/NNNN-slug`, PR `docs(specs): NNNN …` | Revisar y fusionar el PR |

Consejos:
- Si la conversación se alarga, no pasa nada por cortar: todo queda en `specs/NNNN-slug/`. Para retomar: *"retoma /iniciar-spec de specs/NNNN-slug: lee la spec y dime en qué paso estamos"*.
- Las piezas sueltas existen por si las necesitas fuera del flujo: `/spec`, `/clarify`, `/plan-feature`, `/analyze`.
- Ten **como máximo 1–2 specs aprobadas por delante** de la que implementas; si no, se quedan viejas.

## 5. Implementar una spec: `/iniciar-impl NNNN`

**Cuándo:** fila 10. **Dónde:** sesión nueva (`/clear`), con `make infra-up` en marcha.

| Paso | Qué pasa | Qué haces tú |
|---|---|---|
| 1 Validar | Spec `Approved`, dependencias `Implemented`, ADR `Accepted`, `/analyze`, `make check` previo | Resolver lo que bloquee |
| 2 Rama y orden | `feat/NNNN-slug`, frontera de tareas | Decir si quieres paralelizar (por defecto en serie) |
| 3 Tareas | Por tarea: test que falla → código → `make check` → `[estado: done]` → commit | Leer los diffs; preguntar lo que no entiendas |
| 4 Verificación | `/verify`, `make test-int`, `make test-race` (y `make e2e` si hay UI) | — |
| 5 Revisión | Subagente `reviewer`, `/security-review` si toca auth/webhooks/adjuntos/tenants, spec → `Implemented` | — |
| 6 PR | Pregunta antes del push; PR con la plantilla | Revisar y fusionar (squash) |

Skills que aparecen por el camino: `/db-migration` (cambios de esquema), `/new-module` (módulo nuevo), `/new-channel` (canales, Fase 3), `/concurrency-test` (duplicados, carreras, asignación).

---

## 6. Situaciones habituales

| Situación | Qué decir / hacer |
|---|---|
| Empiezo el día | `git switch main && git pull`, `make bootstrap` si cambió `mise.toml`/`.env.example`, `make infra-up`, `claude` → *"Según el playbook, ¿qué toca ahora?"* |
| Retomar una implementación cortada | `/iniciar-impl NNNN` (detecta las tareas `done` y sigue) |
| Retomar una spec a medias | *"retoma /iniciar-spec de specs/NNNN-slug"* |
| La spec resulta imposible o ambigua al implementar | Parar. Cambiar primero la spec (y su PR), luego seguir |
| Decisión estructural nueva | `/adr <título>` |
| Quiero entender cómo lo hace Chatwoot | `/chatwoot-ref <funcionalidad>` (solo comportamiento, nunca se copia código) |
| `make check` falla | `/verify` resume los fallos y la causa probable |
| Contexto de Claude muy lleno | `/compact conserva las decisiones de la spec NNNN` o `/clear` y retomar |
| Algo que no entiendo de Go | *"explícame este cambio línea por línea"* (y el output style *Learning*) |
| Trabajo en paralelo | `git worktree add ../omni-<x> -b feat/NNNN-<slug>` y un `claude` por carpeta ([05 §9](../plan/05_GUIA_CLAUDE_CODE.md)) |

## 7. Ramas y títulos de PR

| Trabajo | Rama | Título del PR |
|---|---|---|
| Escribir la spec 0001 | `spec/0001-walking-skeleton` | `docs(specs): 0001 walking skeleton` |
| Implementar la spec 0001 | `feat/0001-walking-skeleton` | `feat(platform): walking skeleton with healthz and GET /me (spec 0001)` |
| Corrección fuera de spec | `fix/whatsapp-duplicate-status` | `fix(whatsapp): ignore duplicate status webhooks` |
| Documentación / ADR | `docs/adr-channels-license` | `docs(adr): set channel order and license` |

El nombre de la rama de una spec es **el mismo** que su carpeta en `specs/`, así se encuentra todo con un solo nombre. El título del PR se entiende sin abrirlo; nada de "update" o "changes".

## 8. Qué hace falta para dar algo por terminado

- **Spec:** `Approved`, `plan.md` y `tasks.md`, `/analyze` dice "Listo para implementar: sí", PR de docs fusionado.
- **Tarea:** test escrito antes en lo crítico, `make check` verde, `[estado: done]`, un commit (Conventional Commits, sin líneas de atribución de IA).
- **Spec implementada:** criterios de aceptación con su test, integración y carreras verdes, `reviewer` sin hallazgos abiertos, docs/contratos actualizados, spec en `Implemented`, PR fusionado.
- **Fase:** su criterio de salida en [06_ROADMAP_FASES.md](../plan/06_ROADMAP_FASES.md).

## 9. Mantener este documento

Cuando cambie el proceso (skills nuevas, otra fase, otro orden), actualiza la tabla de la sección 2 en el mismo PR. Las fechas de "hecho" de la sección 3 son la única parte que envejece: el estado real siempre se comprueba en el repo.
