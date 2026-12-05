# Próximos pasos (desde hoy)

> Para el día a día ("¿qué toca ahora?") usa [PLAYBOOK_DESARROLLO.md](PLAYBOOK_DESARROLLO.md).

> Orden pensado para dedicación variable fuera del horario laboral. Cada bloque es una o dos sesiones. Detalle de la Fase 0 en [docs/plan/06_ROADMAP_FASES.md](../plan/06_ROADMAP_FASES.md).

## Sesión 1 · Entorno (1 h)
1. `git clone https://github.com/Olmedo1996/omni.git ~/code/omni` y sigue [LOCAL_SETUP.md](LOCAL_SETUP.md) hasta `make doctor` sin errores y `make infra-up`.
2. `make chatwoot-ref` (referencia en `~/code/chatwoot`).
3. `claude` en la raíz → `/login`, acepta la carpeta y los MCP, `/output-style` → Learning.
4. Primera prueba: pide *"Resume en 10 líneas qué es este proyecto y qué decisiones faltan, leyendo docs/plan/00 y docs/adr/README.md"*. Si responde bien, el contexto está cargando.

## Sesión 2 · Cuentas de canales (30 min, gratis, sin código)
Así tendrás las credenciales listas cuando llegue la Fase 3:
1. Bot de Telegram con BotFather → token en `.env` → `bash scripts/channels/telegram.sh me` ([TELEGRAM.md](channels/TELEGRAM.md) pasos 1–2).
2. Cuenta de desarrollador de Meta + app + número de prueba → `make whatsapp-hello` ([WHATSAPP_CLOUD_API.md](channels/WHATSAPP_CLOUD_API.md) pasos 1–2). No hace falta método de pago para esto.

## Sesiones 3–4 · Decisiones pendientes
Responde (o pide a Claude que te las plantee una a una con `/adr`):
- ADR-0029 una conversación activa por contacto+inbox · ADR-0030 quién responde ("Tomar" / traspaso) · ADR-0027 licencia · ADR-0033 flujo de specs.
- Orden de canales (ADR-0028): valorar Telegram antes que WhatsApp como primer canal real, porque se prueba gratis y sin verificación.

## Sesiones 5–8 · Investigación (tareas 0.3–0.6)
Prompts sugeridos:
- *"Usa el subagente researcher con /chatwoot-ref para hacer el inventario funcional de Chatwoot por módulo en docs/research/chatwoot-features.md, priorizado MVP / después / nunca."*
- *"researcher: recopila issues de GitHub de Chatwoot sobre duplicados, asignación, automatizaciones y rendimiento en docs/research/chatwoot-issues.md, con enlaces."*
- *"Crea docs/GLOSSARY.md y docs/JOURNEYS.md (agente, supervisor, admin, cliente final) a partir de docs/ y docs/research/."*

## Estrategia: ¿todas las specs primero o empezar a construir?

**Ni todas las specs primero ni código ya.** Recomendación: un mapa ligero de todo + specs detalladas justo a tiempo, una o dos por delante de lo que se implementa.

| Opción | Problema |
|---|---|
| Escribir todas las specs (y el modelo de datos completo) antes de programar | Con 20–30 specs, las últimas se quedan viejas antes de llegar a ellas: lo que aprendas en las primeras (Go, sqlc, RLS, cómo se comporta el simulador) cambia las siguientes. Semanas sin nada que funcione |
| Empezar a programar sin specs | Repites los fallos de Chatwoot que justamente quieres evitar (duplicados, carreras, asignación) |
| **Mapa + specs a tiempo** (recomendado) | Visión completa barata de cambiar, detalle solo donde vas a trabajar |

Orden concreto:
1. **Modelo de datos de referencia** (una vez, sin código): `/chatwoot-ref modelo de datos completo (db/schema.rb): tablas, relaciones, índices y constraints por módulo` → `docs/research/chatwoot-data-model.md`. Después pide a Claude que actualice `docs/DOMAIN_MODEL.md` con el modelo de omni a **nivel de entidades y relaciones** (sin columnas definitivas), marcando qué mejora respecto a Chatwoot (tenant_id + RLS, `webhook_receipts`, `seq` por conversación, `version`, una conversación activa por contacto+inbox…).
2. **Spec 0000 · alcance del MVP** con `/iniciar-spec`: no detalla features, lista el **backlog de specs** (una línea cada una, en orden y con dependencias) y qué queda fuera.
3. **Spec 0001 · walking skeleton** con `/iniciar-spec` → `/iniciar-impl 0001`. Es la tarea 0.12: deja montada toda la tubería (Go, migraciones, OpenAPI, React, CI).
4. Desde ahí, por cada spec del backlog: `/iniciar-spec <siguiente>` (con las columnas reales de sus tablas) → `/iniciar-impl NNNN`. Ten como máximo **una o dos specs aprobadas por delante** de la que implementas.

Las columnas exactas de cada tabla se deciden en la spec que crea esa tabla (sección 8), no en el modelo global.

## Las dos skills de proceso

| Skill | Qué hace | Termina en |
|---|---|---|
| `/iniciar-spec <descripción>` | Contexto → investigación (`researcher` + `/chatwoot-ref`) → interrogatorio por rondas con recomendación (método *grilling*) → `/spec` → `/clarify` → 🚦 apruebas → `/plan-feature` → `/analyze` | `specs/NNNN-slug/` con spec Approved, plan y tareas listas |
| `/iniciar-impl NNNN` | Valida (Approved, dependencias, `/analyze`, `make check` previo) → rama → tareas en orden con TDD, un commit por tarea → `/verify` + integración + carreras → `reviewer` + `/security-review` → PR | PR listo para revisar; se puede retomar si se corta |

Opcional: instala las skills de Matt Pocock (`claude plugin install mattpocock-skills@claude-plugins-official`); si están, `/iniciar-spec` usa su `grilling` y `domain-modeling`, e `/iniciar-impl` su `tdd`. Si no, siguen el mismo método escrito dentro de las skills.
