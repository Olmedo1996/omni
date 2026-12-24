# omni

> Plataforma open source de atención al cliente omnicanal: una bandeja unificada para widget web, WhatsApp, email, Telegram y más, con asignación inteligente, automatizaciones fiables e IA con humano en el bucle. Disponible como SaaS o para instalar en tus propios servidores.

**Estado:** Fase 0 (preparación). Todavía no hay código de producto. · Nombre provisional.

## Por qué otro helpdesk

Toma como referencia funcional a Chatwoot y se reconstruye desde cero con otra arquitectura para resolver sus problemas más reportados:

- **Cero mensajes duplicados**: ingestión idempotente garantizada por la base de datos.
- **Sin race conditions**: una conversación activa por contacto, orden determinista de mensajes, concurrencia optimista.
- **Propiedad clara de la conversación**: quién responde, traspasos y aviso de colisión en tiempo real.
- **Asignación que respeta disponibilidad y capacidad**, explicable para supervisores.
- **Automatizaciones sin bucles ni ejecuciones repetidas**, con modo prueba y log visible.
- **Escala y resiliencia**: roles de proceso separados, colas con backpressure, aislamiento de fallos.
- **Multi-tenant seguro** (RLS + tests adversariales) y SSO empresarial (OIDC, SAML, LDAP/AD).

## Stack

Go (monolito modular, hexagonal) · PostgreSQL + pgvector · River (jobs) · Valkey · S3 compatible · WebSockets · OpenAPI (oapi-codegen + Orval) · React + Vite + TypeScript · TanStack Router/Query/Virtual · shadcn/ui + Tailwind · OpenTelemetry · Sentry. Detalle en [docs/TECH_STACK.md](docs/TECH_STACK.md) y [docs/adr/](docs/adr/README.md).

## Empezar (desarrollo local)

Guía completa, con requisitos y problemas frecuentes: **[docs/guides/LOCAL_SETUP.md](docs/guides/LOCAL_SETUP.md)**.

```bash
# 0. Clonar (en Windows: dentro de WSL, en ~/code)
git clone https://github.com/Olmedo1996/omni.git && cd omni
# 1. Sistema base (una vez)
bash scripts/setup/macos.sh        # o scripts/setup/linux.sh (Ubuntu/Debian/WSL2), o scripts\setup\windows.ps1
# 2. Herramientas del proyecto, .env y hooks
bash scripts/bootstrap.sh
# 3. Comprobar
make doctor
# 4. Infraestructura local
make infra-up                      # PostgreSQL, Valkey, S3, Mailpit
# 5. (Opcional) Chatwoot como referencia de solo lectura en ../chatwoot
make chatwoot-ref
# 6. Trabajar con Claude Code
claude
```

`make help` lista todos los comandos.

| Servicio local | URL |
|---|---|
| PostgreSQL | `postgres://omni:omni@localhost:5432/omni` |
| Valkey | `redis://localhost:6379` |
| S3 (API / consola) | http://localhost:9000 · http://localhost:9001/rustfs/console/ |
| Mailpit (emails enviados) | http://localhost:8025 |
| Grafana LGTM (`make infra-up-obs`) | http://localhost:3000 |

## Documentación

| Empieza aquí | |
|---|---|
| [docs/plan/00_LEEME_PRIMERO.md](docs/plan/00_LEEME_PRIMERO.md) | Plan de desarrollo, primeros pasos |
| [docs/guides/LOCAL_SETUP.md](docs/guides/LOCAL_SETUP.md) | Instalación local paso a paso |
| [docs/guides/self-hosting/](docs/guides/self-hosting/README.md) | Instalar Omni en tu servidor con Docker Compose y HTTPS |
| [docs/guides/NEXT_STEPS.md](docs/guides/NEXT_STEPS.md) | Qué hacer a continuación, sesión a sesión |
| [docs/plan/05_GUIA_CLAUDE_CODE.md](docs/plan/05_GUIA_CLAUDE_CODE.md) | Cómo trabajar con Claude Code en este repo |
| [docs/guides/channels/](docs/guides/channels/) | Configurar Telegram y WhatsApp Cloud API (desactivados por defecto) |
| [docs/plan/06_ROADMAP_FASES.md](docs/plan/06_ROADMAP_FASES.md) | Roadmap por fases |
| [docs/adr/](docs/adr/README.md) | Decisiones de arquitectura |
| [docs/OVERVIEW.md](docs/OVERVIEW.md) | Visión y decisiones iniciales |
| [docs/](docs/) | Arquitectura, dominio, mensajería, seguridad, IA, observabilidad |

## Estructura

```text
.claude/        agentes, skills, hooks y permisos de Claude Code
cmd/ internal/  backend Go (se crea en la Fase 0, tarea 0.12)
web/            frontend (workspace pnpm)
contracts/      OpenAPI y esquemas de eventos (fuente de verdad)
specs/          especificaciones por feature
docs/           documentación, plan y ADRs
scripts/        instalación y utilidades
infrastructure/ configuración de la infraestructura local
```

## Licencia

- Servidor y panel: [AGPL-3.0](LICENSE). Puedes usarlo, cambiarlo e instalarlo en tu empresa sin obligaciones extra; si ofreces una versión modificada como servicio en red, publica tus cambios con la misma licencia.
- Widget web que se pega en los sitios (`web/apps/widget`): [MIT](web/apps/widget/LICENSE).
- Las dependencias se revisan con `make licenses` ([ADR-0027](docs/adr/0027-license.md)).
