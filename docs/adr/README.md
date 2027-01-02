# Índice de ADRs

| ADR | Título | Estado |
|---|---|---|
| [0001](0001-go-backend.md) | Go para el backend | Accepted |
| [0002](0002-react-vite-spa.md) | React + Vite como SPA principal | Accepted |
| [0003](0003-modular-monolith.md) | Monolito modular | Accepted |
| [0004](0004-hexagonal-ddd.md) | Arquitectura hexagonal y DDD pragmático | Accepted |
| [0005](0005-postgresql.md) | PostgreSQL como sistema de registro (pgx + sqlc) | Accepted |
| [0006](0006-shared-schema-tenancy.md) | Multi-tenancy con esquema compartido + RLS | Accepted |
| [0007](0007-channel-providers.md) | Canales con puertos y adaptadores | Accepted |
| [0008](0008-outbox-inbox.md) | Transactional Outbox e Inbox | Accepted |
| [0009](0009-rest-openapi.md) | REST + OpenAPI | Accepted |
| [0010](0010-websocket-realtime.md) | WebSockets para tiempo real | Accepted |
| [0011](0011-otel-sentry.md) | OpenTelemetry y Sentry | Accepted |
| [0012](0012-pgvector.md) | pgvector para recuperación de IA | Accepted |
| [0013](0013-no-full-cqrs.md) | Sin CQRS/event sourcing completos al inicio | Accepted |
| [0014](0014-no-microservices.md) | Sin microservicios al inicio | Accepted |
| [0015](0015-ai-human-in-loop.md) | IA con humano en el bucle | Accepted |
| [0016](0016-river-jobs.md) | River como sistema de jobs y outbox interno | Accepted |
| [0017](0017-contract-first-openapi.md) | Contract-first OpenAPI con oapi-codegen y Orval | Accepted |
| [0018](0018-uuidv7.md) | UUIDv7 como identificadores | Accepted |
| [0019](0019-process-roles.md) | Roles de proceso api, ingest, worker y realtime | Accepted |
| [0020](0020-session-cookies.md) | Sesiones con cookie HttpOnly y CSRF | Accepted |
| [0021](0021-conversation-sequence.md) | Secuencia por conversación como orden canónico | Accepted |
| [0022](0022-optimistic-concurrency.md) | Concurrencia optimista con version y ETag/If-Match | Accepted |
| [0023](0023-frontend-features.md) | Frontend hexagonal por features, fluido y ligero | Accepted (estructura → ADR-0036) |
| [0024](0024-monorepo.md) | Monorepo: Go en la raíz y web/ como workspace pnpm | Accepted |
| [0025](0025-simulator-channel.md) | Canal simulador como proveedor de primera clase | Accepted |
| [0026](0026-deployment-saas-and-self-hosted.md) | Despliegue dual SaaS y self-hosted | Accepted |
| [0027](0027-license.md) | Licencia open source (AGPL-3.0 + MIT widget) | Accepted |
| [0028](0028-initial-channels.md) | Canales iniciales (WhatsApp → Telegram → widget → email) | Accepted (revisada 2026-12-05) |
| [0029](0029-one-active-conversation.md) | Una conversación activa por contacto e inbox | Accepted |
| [0030](0030-conversation-ownership.md) | Propiedad de la conversación y quién responde (abierta por defecto, como Chatwoot) | Accepted |
| [0031](0031-authentication-providers.md) | Autenticación multi-proveedor | Accepted (dirección) |
| [0032](0032-valkey-and-generic-s3.md) | Valkey y almacenamiento S3 genérico | Accepted |
| [0033](0033-spec-workflow-own-skills.md) | Flujo de specs con skills propias (no adoptar GitHub Spec Kit por ahora) | Accepted |
| [0034](0034-horizontal-scalability.md) | Escalado horizontal como requisito de diseño | Accepted |
| [0035](0035-biome.md) | Biome como linter y formateador del frontend (sustituye a ESLint) | Accepted (límites → ADR-0036) |
| [0036](0036-frontend-hexagonal-modules.md) | Frontend hexagonal por módulos con puertos, casos de uso y DI manual | Accepted |
| [0037](0037-tenant-root-and-user-scoped-reads.md) | Tabla de empresas global y lectura de membresías por persona con RLS | Accepted |
| [0038](0038-web-ui-and-i18n-stack.md) | Tailwind + shadcn/ui (Radix) e i18next para la interfaz | Accepted |
| [0040](0040-encrypted-provider-credentials.md) | Cifrado de credenciales de proveedor en la aplicación (AES-256-GCM, claves por variable de entorno) | Accepted |
| [0041](0041-realtime-websocket-library-and-fanout.md) | Biblioteca WebSocket y fanout por LISTEN/NOTIFY | Accepted |
| [0042](0042-list-virtualization.md) | Virtualización de listas con `@tanstack/react-virtual` | Accepted |
| [0043](0043-caddy-production-proxy.md) | Caddy como proxy de la instalación de producción | Accepted |
| [0044](0044-preact-web-widget.md) | Preact para el widget de chat web | Accepted |
| [0045](0045-web-push-standard-library.md) | Push del navegador con la librería estándar de Go | Accepted |
| [0046](0046-email-imap-and-html-sanitizer.md) | Librerías del canal de correo: IMAP, MIME, saneador de HTML y SMTP de pruebas | Accepted |
| [0047](0047-mfa-totp-and-qr.md) | Inicio de sesión en dos pasos: TOTP propio y QR dibujado en el servidor | Accepted |
| [0048](0048-rich-composer-markdown-and-bundle-budget.md) | Editor con formato (Lexical), Markdown convertido por canal en el servidor, fuente Geist (reemplazada por la 0052) y presupuesto web de 300 KB | Accepted |
| [0049](0049-knowledge-pdf-text.md) | Texto de los PDF de la base de conocimiento: `ledongthuc/pdf`, sin guardar el archivo | Accepted |
| [0050](0050-passkeys-go-webauthn.md) | Passkeys: `go-webauthn/webauthn`, credenciales descubribles con verificación del usuario | Accepted |
| [0051](0051-flow-builder-react-flow.md) | Lienzo del constructor de flujos: React Flow (`@xyflow/react`), solo en su página | Accepted |
| [0052](0052-inter-font.md) | Letra Inter en el panel (reemplaza la fuente de la 0048) | Accepted |

Las ADR 0001–0015 vienen de `docs/DECISIONS.md`; 0016–0025 del plan (`docs/plan/03 §9`); 0026–0031 de las decisiones de Diego del 23/11/2026. Para crear una nueva: `/adr <título>`.
