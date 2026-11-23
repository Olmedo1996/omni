# Omnichannel Platform — Architecture & AI Context

> Documentación fundacional para reconstruir una plataforma SaaS omnicanal inspirada en Chatwoot, con arquitectura propia, modular, extensible y preparada para capacidades de IA.

**Estado:** propuesta inicial  
**Versión documental:** 0.1.0  
**Idioma principal:** español  
**Código, nombres técnicos y contratos:** inglés

## Objetivo

Construir desde cero una plataforma de atención al cliente omnicanal que permita a múltiples organizaciones centralizar conversaciones, administrar agentes y equipos, conectar canales externos, automatizar procesos y añadir capacidades de IA.

Chatwoot es la referencia funcional principal. No se busca copiar su implementación interna: se estudiarán sus funcionalidades y comportamientos para construir un producto propio, mejorar sus límites arquitectónicos y documentar explícitamente las decisiones.

## Decisiones principales

| Área | Decisión |
|---|---|
| Producto | Plataforma omnicanal inspirada en Chatwoot |
| Modelo | SaaS multi-tenant |
| Backend | Go |
| HTTP | `net/http` + Chi |
| Frontend | React + Vite + TypeScript |
| Routing | TanStack Router |
| Server state | TanStack Query |
| Virtualización | TanStack Virtual, donde sea necesario |
| UI | shadcn/ui + Tailwind CSS |
| Formularios | React Hook Form + Zod |
| Estado local | Zustand, con uso limitado |
| Contratos | OpenAPI 3 |
| Cliente frontend | Orval |
| Base de datos | PostgreSQL |
| Acceso a datos Go | pgx + sqlc |
| Migraciones | goose |
| Vectores | pgvector, en el módulo de IA |
| Cache/coordinación | Redis |
| Archivos | S3 compatible |
| Tiempo real | WebSockets |
| Eventos confiables | Transactional Outbox / Inbox |
| Observabilidad | OpenTelemetry |
| Error tracking | Sentry |
| Métricas | Prometheus + Grafana |
| Logs | slog + Loki |
| Trazas | OpenTelemetry + Tempo |
| Testing Go | testing + Testify + Testcontainers |
| Testing frontend | Vitest + Testing Library + Playwright |
| Arquitectura | Modular Monolith + Hexagonal Architecture + DDD pragmático |
| Desarrollo | Docs-first y Spec-driven con agentes de IA |

## Documentos

- [Contexto del proyecto para IA](docs/PROJECT_CONTEXT.md)
- [Arquitectura objetivo](docs/ARCHITECTURE.md)
- [Stack tecnológico](docs/TECH_STACK.md)
- [Modelo de dominio y módulos](docs/DOMAIN_MODEL.md)
- [Mensajería, canales y concurrencia](docs/MESSAGING_AND_CHANNELS.md)
- [Multi-tenancy y seguridad](docs/MULTITENANCY_SECURITY.md)
- [IA, RAG y pgvector](docs/AI_STRATEGY.md)
- [Observabilidad y calidad](docs/OBSERVABILITY_AND_QUALITY.md)
- [Estrategia de trabajo con agentes](docs/AI_AGENT_WORKFLOW.md)
- [Roadmap](docs/ROADMAP.md)
- [Mejoras y riesgos a considerar](docs/IMPROVEMENTS_AND_RISKS.md)
- [ADRs iniciales](docs/DECISIONS.md)
- [Referencias técnicas](docs/REFERENCES.md)

## Cómo debe utilizarse

1. Leer este README y `PROJECT_CONTEXT.md` antes de cualquier tarea.
2. Leer los documentos específicos del módulo que se vaya a modificar.
3. Consultar los ADR antes de proponer cambios estructurales.
4. Para cada funcionalidad, crear una especificación con criterios de aceptación.
5. No implementar funcionalidades no solicitadas por inferencia.
6. No contradecir una decisión aceptada sin proponer un ADR que explique el cambio.
7. Mantener documentación, contratos, pruebas e implementación sincronizados.

## Alcance y límites

La intención es lograr cobertura funcional amplia respecto de Chatwoot, pero por fases. "Soportar todos los canales" significa diseñar una arquitectura extensible y planificar integraciones para todos los canales relevantes; no significa que todos estén implementados en el MVP ni que todos los proveedores expongan las mismas capacidades.

Las capacidades concretas, restricciones, permisos, límites y políticas de cada proveedor deben verificarse contra su documentación oficial al implementar cada integración.
