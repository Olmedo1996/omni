# Índice de ADRs

| ADR | Título | Estado |
|---|---|---|
| [0001](0001-go-backend.md) | Go para el backend | Proposed |
| [0002](0002-react-vite-spa.md) | React + Vite como SPA principal | Proposed |
| [0003](0003-modular-monolith.md) | Monolito modular | Proposed |
| [0004](0004-hexagonal-ddd.md) | Arquitectura hexagonal y DDD pragmático | Proposed |
| [0005](0005-postgresql.md) | PostgreSQL como sistema de registro (pgx + sqlc) | Proposed |
| [0006](0006-shared-schema-tenancy.md) | Multi-tenancy con esquema compartido + RLS | Proposed |
| [0007](0007-channel-providers.md) | Canales con puertos y adaptadores | Accepted |
| [0008](0008-outbox-inbox.md) | Transactional Outbox e Inbox | Proposed |
| [0009](0009-rest-openapi.md) | REST + OpenAPI | Proposed |
| [0010](0010-websocket-realtime.md) | WebSockets para tiempo real | Proposed |
| [0011](0011-otel-sentry.md) | OpenTelemetry y Sentry | Proposed |
| [0012](0012-pgvector.md) | pgvector para recuperación de IA | Proposed |
| [0013](0013-no-full-cqrs.md) | Sin CQRS/event sourcing completos al inicio | Proposed |
| [0014](0014-no-microservices.md) | Sin microservicios al inicio | Proposed |
| [0015](0015-ai-human-in-loop.md) | IA con humano en el bucle | Proposed |
| [0016](0016-river-jobs.md) | River como sistema de jobs y outbox interno | Proposed |
| [0017](0017-contract-first-openapi.md) | Contract-first OpenAPI con oapi-codegen y Orval | Proposed |
| [0018](0018-uuidv7.md) | UUIDv7 como identificadores | Proposed |
| [0019](0019-process-roles.md) | Roles de proceso api, ingest, worker y realtime | Proposed |
| [0020](0020-session-cookies.md) | Sesiones con cookie HttpOnly y CSRF | Proposed |
| [0021](0021-conversation-sequence.md) | Secuencia por conversación como orden canónico | Proposed |
| [0022](0022-optimistic-concurrency.md) | Concurrencia optimista con version y ETag/If-Match | Proposed |
| [0023](0023-frontend-features.md) | Frontend hexagonal por features, fluido y ligero | Accepted |
| [0024](0024-monorepo.md) | Monorepo: Go en la raíz y web/ como workspace pnpm | Proposed |
| [0025](0025-simulator-channel.md) | Canal simulador como proveedor de primera clase | Proposed |
| [0026](0026-deployment-saas-and-self-hosted.md) | Despliegue dual SaaS y self-hosted | Accepted |
| [0027](0027-license.md) | Licencia open source (recomendada: AGPL-3.0 + MIT widget) | Proposed (open source confirmado) |
| [0028](0028-initial-channels.md) | Canales iniciales (WhatsApp → Telegram → email) | Accepted (revisada 2026-12-05) |
| [0029](0029-one-active-conversation.md) | Una conversación activa por contacto e inbox | Proposed |
| [0030](0030-conversation-ownership.md) | Propiedad de la conversación y quién responde | Proposed |
| [0031](0031-authentication-providers.md) | Autenticación multi-proveedor | Accepted (dirección) |
| [0032](0032-valkey-and-generic-s3.md) | Valkey y almacenamiento S3 genérico | Proposed |
| [0033](0033-spec-workflow-own-skills.md) | Flujo de specs con skills propias (no adoptar GitHub Spec Kit por ahora) | Proposed |
| [0034](0034-horizontal-scalability.md) | Escalado horizontal como requisito de diseño | Accepted |

Las ADR 0001–0015 vienen de `docs/DECISIONS.md`; 0016–0025 del plan (`docs/plan/03 §9`); 0026–0031 de las decisiones de Diego del 23/11/2026. Para crear una nueva: `/adr <título>`.
