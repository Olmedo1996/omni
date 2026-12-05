# 05 · Guía práctica: preparar y usar Claude Code en tu ordenador

> Pensada para aprender. Cada paso explica **qué** haces y **por qué**. Todos los archivos que se mencionan ya están en este repositorio. Claude Code evoluciona rápido: si un comando no coincide, ejecuta `/help` o consulta https://code.claude.com/docs y ajusta.

## 0. Modelo mental (lee esto primero)

Claude Code es un agente que **lee tu repo, ejecuta comandos y edita archivos** en tu terminal. Tiene una **ventana de contexto** limitada: todo lo que lee (archivos, salidas de comandos) la va llenando. Casi todo lo que sigue sirve para tres cosas:

1. **Darle el contexto correcto** sin llenarlo de ruido → `CLAUDE.md` cortos, docs enlazados, tareas pequeñas.
2. **Darle herramientas para comprobar su trabajo** → `make check`, tests, hooks. Un agente que puede verificar es diez veces mejor que uno que no.
3. **Ponerle barandillas** → permisos, hooks que bloquean, revisión antes de fusionar.

| Pieza | Qué es | Dónde vive | Cuándo se usa |
|---|---|---|---|
| `CLAUDE.md` | Memoria del proyecto: reglas, comandos, mapa | Raíz y subcarpetas | Se carga automáticamente al empezar (los de subcarpetas al trabajar en ellas) |
| Settings | Permisos, hooks, variables | `.claude/settings.json` (compartido) y `.claude/settings.local.json` (tuyo, no se sube) | Siempre |
| Subagentes | "Especialistas" con su propio contexto y herramientas | `.claude/agents/*.md` | Claude los delega (o tú se lo pides): investigar, revisar, explorar |
| Skills / comandos | Procedimientos reutilizables que invocas con `/nombre` | `.claude/skills/<nombre>/SKILL.md` | Flujos repetidos: crear spec, ADR, módulo, verificar |
| Hooks | Scripts que el *harness* ejecuta en eventos (antes/después de editar, al terminar) | En settings + `.claude/hooks/` | Formatear, bloquear archivos prohibidos, avisar |
| MCP | Conectores a herramientas externas (docs, navegador, BD) | `.mcp.json` | Cuando Claude necesita algo fuera del repo |

**Diferencia clave**: lo que pones en `CLAUDE.md` es una *petición* (Claude normalmente la sigue). Lo que pones en un **hook** se ejecuta *siempre* (lo garantiza el programa). Las reglas críticas ("nunca edites archivos generados") → hook. Las de estilo → `CLAUDE.md`.

## 1. Instalar el entorno

El repo trae scripts que instalan todo. Ejecútalos desde la raíz del repo:

| Sistema | Comando | Qué instala |
|---|---|---|
| macOS | `bash scripts/setup/macos.sh` | Homebrew (si falta), git, gh, jq, mise, OrbStack (Docker), Claude Code |
| Ubuntu/Debian o **WSL2** | `bash scripts/setup/linux.sh` | git, gh, jq, build-essential, mise, Docker Engine, Claude Code |
| Windows | `powershell -ExecutionPolicy Bypass -File scripts\setup\windows.ps1` (como administrador) | WSL2 + Ubuntu, Docker Desktop, Windows Terminal; después, dentro de WSL, ejecuta `linux.sh` |

Después, en cualquier sistema:
```bash
bash scripts/bootstrap.sh     # mise install (Go, Node, pnpm, sqlc, goose, golangci-lint, oapi-codegen...), permisos de hooks, .env, CLAUDE.local.md
make doctor                   # comprueba versiones y que Docker funciona
make infra-up                 # PostgreSQL+pgvector, Valkey, S3 (RustFS), Mailpit, Grafana LGTM
```

> **Qué es mise y por qué:** `mise.toml` fija la versión exacta de Go, Node, pnpm y de cada herramienta. Así tú, otro desarrollador y el CI usáis las mismas versiones, y Claude no se encuentra con "en mi máquina funciona". `mise install` las descarga; al entrar en la carpeta se activan solas.

En Windows trabaja **siempre dentro de WSL** (`~/code/omni`), no en `C:\`: es mucho más rápido y los scripts son bash.

Dentro de Claude Code, una vez:
- `/login` con tu cuenta.
- `/config` → revisa tema, modelo por defecto y notificaciones.
- `/output-style` → prueba **Learning** o **Explanatory** mientras aprendes: Claude explica sus decisiones y te deja pequeñas partes para que las escribas tú (marcadas con `TODO(human)`). Muy útil en Go si es nuevo para ti.
- `/terminal-setup` si quieres Shift+Enter para saltos de línea.

## 2. Subir el repositorio a GitHub

> ✅ Hecho: el repo está en https://github.com/Olmedo1996/omni. Para empezar en tu máquina: `git clone` y sigue [docs/guides/LOCAL_SETUP.md](../guides/LOCAL_SETUP.md). Lo siguiente se deja como referencia.

El repositorio ya viene con un commit inicial. Crea en GitHub un repo **vacío** (sin README ni licencia) y súbelo:
```bash
gh repo create omni --private --source=. --remote=origin --push
# o, si lo creaste desde la web:
git remote add origin git@github.com:<tu-usuario>/omni.git && git push -u origin main
```
Después abre Claude **en la raíz del repo**: `cd omni && claude`. La primera vez te preguntará si confías en la carpeta y si apruebas los servidores MCP de `.mcp.json`: acepta.

> Por qué no usar `/init` ahora: `/init` genera un `CLAUDE.md` analizando el código existente. Como todavía no hay código, el `CLAUDE.md` del repo ya está escrito a partir de tus docs. Cuando exista el esqueleto, ejecuta `/init` y pide que **fusione** lo nuevo sin borrar tus reglas.

### Las "memorias" de Claude Code

| Archivo | Alcance | ¿Se sube a git? |
|---|---|---|
| `CLAUDE.md` (raíz, `internal/`, `web/`) | Reglas del proyecto para todos | Sí |
| `CLAUDE.local.md` | Tus notas personales de este proyecto (p. ej. referencias de UX privadas) | No (está en `.gitignore`) |
| `~/.claude/CLAUDE.md` | Tus preferencias para todos tus proyectos (idioma, estilo) | No, vive en tu usuario |
| Memoria automática | Lo que Claude aprende mientras trabaja (gestiónala con `/memory`) | No |

Sugerencia para `~/.claude/CLAUDE.md`: "Respóndeme en español; código, commits y nombres en inglés. Explícame los conceptos nuevos de Go cuando los uses."

## 3. `CLAUDE.md`: la memoria del proyecto

Ver [`CLAUDE.md`](../../CLAUDE.md), [`internal/CLAUDE.md`](../../internal/CLAUDE.md) y [`web/CLAUDE.md`](../../web/CLAUDE.md).

Buenas prácticas:
- **Corto** (idealmente < 150 líneas el raíz). Se lee entero en cada sesión: cada línea compite con tu tarea.
- **Comandos exactos** (`make check`, `make test-int`) y **reglas no obvias**. No repitas lo que Claude ya sabe (qué es Go).
- **Enlaces, no copias**: "Antes de tocar mensajería lee `docs/MESSAGING_AND_CHANNELS.md`". Puedes usar `@docs/archivo.md` para importarlo siempre, pero úsalo con moderación (importar = cargar siempre).
- **Jerárquico**: reglas de backend en `internal/CLAUDE.md`, de frontend en `web/CLAUDE.md`; solo se cargan cuando trabaja ahí.
- **Vivo**: cuando Claude se equivoque dos veces en lo mismo, añade una línea. Atajo: escribe `#` al inicio de un mensaje para guardar una nota en memoria, o `/memory` para editar.
- `CLAUDE.local.md` (en `.gitignore`) para tus preferencias personales que no quieres imponer a otro dev.

## 4. Permisos (`.claude/settings.json`)

Ver [`.claude/settings.json`](../../.claude/settings.json). Idea:
- `allow`: comandos seguros y frecuentes (`make test`, `go test`, `pnpm lint`, `git status/diff/log`) → no te pregunta cada vez.
- `ask`: cosas con efecto fuera (`git push`, `gh pr create`).
- `deny`: leer `.env`, secretos, `git push --force`, `rm -rf`.
- Revisa y ajusta con `/permissions`. Modos: pulsa **Shift+Tab** para alternar entre normal, *auto-accept edits* y **plan mode**.

## 5. Subagentes (`.claude/agents/`)

Un subagente es otra instancia de Claude con **su propio contexto limpio**, un *system prompt* propio y herramientas limitadas. Devuelve solo un resumen al hilo principal. Sirve para:
- **Investigar/explorar** mucho sin llenar tu contexto principal (lee 40 archivos, te devuelve 20 líneas).
- **Revisar con ojos frescos** (no está "enamorado" del código que acaba de escribir).
- **Especializar** (reglas de concurrencia muy detalladas que no quieres en `CLAUDE.md`).

Kit recomendado (pocos y útiles; más agentes ≠ mejor):

| Agente | Herramientas | Uso |
|---|---|---|
| `researcher` | Read, Grep, Glob, WebFetch, WebSearch, Write (solo `docs/research/`) | Inventario funcional de Chatwoot, referencias de UX, docs oficiales de proveedores. Separa hechos de suposiciones con URLs. |
| `architect` | Read, Grep, Glob | Revisa specs/planes contra ADRs y límites de módulos. No edita código. |
| `go-backend` | Todas | Implementa en un módulo Go siguiendo hexagonal y tests. |
| `frontend` | Todas | Implementa features React con las reglas de `web/CLAUDE.md`. |
| `reviewer` | Read, Grep, Glob, Bash (solo lectura/tests) | Revisión de diff: tenancy, concurrencia, idempotencia, seguridad, tests faltantes. Bloquea si hay fallo crítico. |

Ficheros en [`.claude/agents/`](../../.claude/agents/). Formato:
```markdown
---
name: reviewer
description: Revisa cambios buscando fallos de aislamiento de tenant, concurrencia, idempotencia y seguridad. Úsalo después de implementar y antes de abrir un PR.
tools: Read, Grep, Glob, Bash
model: inherit
---
(instrucciones del agente)
```
La `description` es lo que Claude lee para decidir cuándo delegar: escríbela como "cuándo usarme". Gestión interactiva: `/agents`. Para invocarlo explícitamente: *"Usa el subagente reviewer sobre el diff actual"*.

**Consejo práctico**: al principio implementa en la sesión principal (ves todo lo que pasa y aprendes) y usa subagentes para **investigar y revisar**. Cuando tengas soltura, delega implementación acotada.

## 6. Skills y comandos (`.claude/skills/`)

Un *skill* es una carpeta con `SKILL.md` (instrucciones + frontmatter) y opcionalmente plantillas o scripts. Lo invocas con `/nombre argumentos`, y Claude también puede usarlo solo si la `description` encaja (puedes impedirlo con `disable-model-invocation: true`). Los antiguos comandos de `.claude/commands/*.md` siguen funcionando igual; los skills son el formato más completo.

Kit incluido:

| Skill | Qué hace |
|---|---|
| `/spec <feature>` | Crea `specs/NNNN-<slug>/spec.md` desde la plantilla, haciendo preguntas si falta información. **No escribe código.** |
| `/plan-feature <carpeta-spec>` | Genera `plan.md` + `tasks.md` (tareas pequeñas con módulo dueño, archivos, tests). |
| `/implement-task <spec> <n>` | Implementa una tarea de `tasks.md`, ejecuta `make check`, actualiza el estado. |
| `/adr <título>` | Crea `docs/adr/NNNN-<slug>.md` con contexto, decisión, alternativas, consecuencias. |
| `/new-module <nombre>` | Esqueleto de módulo Go hexagonal con test y registro en bootstrap. |
| `/verify` | Ejecuta `make check` y resume fallos con la causa probable. |
| `/concurrency-test <caso>` | Escribe un test de integración que lanza N operaciones concurrentes y comprueba invariantes. |
| `/iniciar-spec <descripción>` | **Proceso completo de descubrimiento**: investiga, te interroga por rondas, escribe spec, clarify, plan, tareas y analyze. Para empezar cualquier feature. |
| `/iniciar-impl <NNNN>` | **Proceso completo de implementación**: valida la spec, implementa las tareas con TDD, verifica, revisa y prepara el PR. |
| `/clarify <carpeta-spec>` | Busca ambigüedades en una spec y te hace hasta 5 preguntas con recomendación; anota las respuestas. Entre `/spec` y `/plan-feature`. |
| `/analyze <carpeta-spec>` | Solo lectura: comprueba que spec, plan y tareas cuadran entre sí y con las ADR y reglas de `CLAUDE.md`. Antes de `/implement-task`. |
| `/new-channel <canal>` | Guía para integrar un canal (Telegram, WhatsApp…): investigación oficial, matriz de capacidades, spec, webhook idempotente, tests. |
| `/db-migration <cambio>` | Migración goose nueva y segura (tenant_id, RLS, índices, compatible hacia atrás) + consultas sqlc. |
| `/chatwoot-ref <tema>` | Estudia el código local de Chatwoot (carpeta hermana, solo lectura) y deja notas en `docs/research/`. Ver [CHATWOOT_REFERENCE](../guides/CHATWOOT_REFERENCE.md). |

`/clarify` y `/analyze` toman la idea de GitHub Spec Kit sin instalarlo (ver [ADR-0033](../adr/0033-spec-workflow-own-skills.md)).

Además, Claude Code trae comandos útiles integrados: `/review` o `/code-review` (revisar cambios), `/security-review`, `/clear`, `/compact`, `/context` (ver qué ocupa contexto), `/cost`, `/resume`, `/rewind` (volver atrás un paso), `/mcp`, `/hooks`, `/agents`. Escribe `/` para verlos todos.

## 7. Hooks (barandillas automáticas)

Ver [`.claude/settings.json`](../../.claude/settings.json) y [`.claude/hooks/`](../../.claude/hooks/):

| Evento | Hook | Por qué |
|---|---|---|
| `PreToolUse` (Edit/Write) | `protect-files.sh`: bloquea editar `web/packages/api-client/**`, `*.gen.go`, `*_sqlc.go`, migraciones ya fusionadas, `.env*` | Lo generado se regenera, no se edita; migraciones fusionadas son inmutables. Sale con código 2 y Claude recibe el motivo. |
| `PostToolUse` (Edit/Write) | `format.sh`: `gofmt`/`goimports` en `.go`, `prettier` en `.ts/.tsx` | Formato siempre correcto sin gastar contexto pidiéndolo. |
| `Stop` | (opcional) `notify.sh`: notificación de escritorio | Te avisa cuando termina y puedes hacer otra cosa mientras. |

Cómo funciona: Claude Code pasa un JSON por `stdin` al script (incluye `tool_input.file_path`); el script decide. Código de salida 0 = OK, 2 = bloquear (el `stderr` se le muestra a Claude). Revisa lo configurado con `/hooks`.

> No pongas la suite completa de tests en un hook que se ejecute tras cada edición: será lentísimo. Los tests se ejecutan al final de cada tarea (`/verify`).

## 8. MCP útiles (menos es más)

Cada servidor MCP añade herramientas que ocupan contexto. Empieza con 2–3. Ejemplo en [`.mcp.json`](../../.mcp.json).

| MCP | Para qué | Comentario |
|---|---|---|
| **Context7** | Documentación actualizada de librerías (TanStack, River, pgx, shadcn…) | Evita que Claude use APIs viejas. Muy recomendado. |
| **Playwright** | Que Claude abra tu app en un navegador, haga clic y mire | Para verificar UI y escribir E2E. |
| PostgreSQL | Inspeccionar esquema y ejecutar `EXPLAIN` | No hace falta MCP: Claude usa `make db-shell-ro` (psql con el usuario de solo lectura `omni_ro` que crea el compose). |
| GitHub | PRs/issues | Normalmente **no hace falta**: `gh` en la terminal funciona muy bien y Claude lo usa. |
| Sentry | Leer errores de producción | Más adelante, cuando haya producción. |

Añadir: `claude mcp add <nombre> -- <comando>` (o editar `.mcp.json` en la raíz para compartirlo con el equipo). Ver estado con `/mcp`.

## 9. El flujo de trabajo por feature (el más importante)

```
 1. Investigar   → researcher + /chatwoot-ref: "¿cómo funciona X en Chatwoot? ¿qué se quejan los usuarios?" → docs/research/
 2. Especificar  → /spec <feature> + /clarify → specs/NNNN/spec.md   (TÚ lo revisas y apruebas)
 3. Contrato     → editar contracts/openapi + eventos → PR pequeño       (congela la interfaz)
 4. Planificar   → plan mode (Shift+Tab) + /plan-feature → plan.md, tasks.md; architect lo revisa; /analyze
 5. Implementar  → /implement-task NNNN 1   (una tarea, una rama, tests incluidos)
 6. Verificar    → /verify  (make check)  → no se sigue si falla
 7. Revisar      → reviewer subagente + /code-review + tu lectura del diff
 8. PR           → gh pr create (plantilla) → CI verde → merge (squash)
 9. /clear       → contexto limpio para la siguiente tarea
```

Hábitos que marcan la diferencia:
- **Plan mode antes de cambios no triviales**: Claude explora y propone sin tocar nada; tú corriges el plan (es barato) en vez del código (es caro).
- **Una tarea = una sesión limpia**. `/clear` entre tareas. Si una sesión se alarga, `/compact` con instrucciones ("conserva las decisiones sobre locking").
- **Pídele que pruebe antes de decir "listo"**: "no termines hasta que `make check` pase; si no puedes, explica por qué".
- **Escribe tests primero en lo crítico** (idempotencia, carreras): "escribe primero el test que demuestra que dos webhooks iguales crean un solo mensaje, comprueba que falla, luego implementa".
- **Sé específico**: módulo dueño, archivos permitidos, fuera de alcance. Tu `AI_AGENT_WORKFLOW.md §10` ya tiene un buen prompt base; está adaptado en el skill `implement-task`.
- **Interrumpe pronto**: `Esc` para parar si va por mal camino; `Esc Esc` / `/rewind` para volver a un punto anterior.
- **Lee los diffs**. Estás aprendiendo y eres el responsable final; pide "explícame este cambio línea por línea" cuando algo no lo entiendas.

### Sesiones en paralelo con git worktrees

Para que dos Claude (o tú y otro dev) trabajen a la vez sin pisarse:
```bash
git worktree add ../omni-contacts -b feat/contacts-identity
git worktree add ../omni-web-inbox -b feat/web-inbox-list
# una terminal por carpeta, `claude` en cada una
```
Cada worktree es una copia de trabajo independiente del mismo repo. Asigna módulos distintos (p. ej. backend `contacts` y frontend `inbox-list` contra mocks). Para la BD, cada worktree puede usar una base distinta (`omni_contacts`, `omni_inbox`) en el mismo PostgreSQL de Docker.

## 10. Git, ramas y convenciones

- **Trunk-based**: `main` siempre desplegable; ramas cortas `spec/NNNN-slug` y `feat/NNNN-slug` para specs, y `feat|fix|chore|docs/<modulo>-<desc>` para el resto (ver `CLAUDE.md` → Git).
- **Conventional Commits**: `feat(conversations): reopen resolved conversation on inbound message`. Facilita changelogs.
- **PR pequeños** (< ~400 líneas de diff sin contar generado). Plantilla en [`.github/pull_request_template.md`](../../.github/pull_request_template.md).
- **Squash merge**; protección de `main` con CI obligatorio.
- **CI (GitHub Actions)**: `make check` + `test-race` + `test-int` + drift de generados + `govulncheck` + gitleaks.
- Más adelante: la **GitHub Action de Claude Code** para revisión automática de PRs (`/install-github-app` desde Claude Code).
- Idioma: **código, commits, nombres y contratos en inglés**; docs y specs en español (como ya definiste).

## 11. Tu primera hora con Claude Code (ejercicio guiado)

1. `claude` en el repo → "Lee CLAUDE.md y docs/plan/00_LEEME_PRIMERO.md y resúmeme en 10 líneas qué vamos a construir y qué reglas debes seguir". (Comprueba que entendió.)
2. `/context` → mira cuánto ocupa el contexto inicial.
3. "Usa el subagente researcher para hacer el inventario de funcionalidades de Chatwoot por módulo en docs/research/chatwoot-features.md, con URLs de la documentación oficial."
4. Mientras trabaja, lee `docs/plan/02`. Cuando termine, revisa el inventario y corrige.
5. `/adr River como sistema de jobs` → revisa y acepta.
6. `/clear` y empieza el walking skeleton (Fase 0, paso final) en plan mode.
