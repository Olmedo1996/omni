# Próximos pasos (desde hoy)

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

## Después · Spec del MVP y walking skeleton (0.8 y 0.12)
1. `/spec alcance del MVP` → `/clarify specs/0000-mvp-scope` → apruebas.
2. Walking skeleton en plan mode (Shift+Tab): `cmd/omni` con `/healthz`, una migración, `GET /me` desde OpenAPI, una pantalla React con el cliente Orval, CI verde. Es el primer PR con código.
3. A partir de aquí, cada feature: `/spec → /clarify → /plan-feature → /analyze → /implement-task → /verify → PR`.
