# ADR-0026 · Despliegue dual: SaaS operado por el proyecto y self-hosted

**Estado:** Accepted (decidido por Diego, 2026-11-23) · **Fecha:** 2026-11-23

## Contexto
El producto se ofrecerá como SaaS operado por el autor y también para instalarse en servidores de las empresas cliente. Hoy no hay infraestructura de despliegue.

## Decisión
Un mismo código y un mismo artefacto sirven para ambos modos:
- **Artefacto**: un binario Go (`omni`) con subcomandos por rol + imagen de contenedor + el frontend estático servido por el propio binario o por un proxy.
- **Dependencias mínimas y estándar**: PostgreSQL (con pgvector), un servidor compatible Redis (Valkey), almacenamiento compatible S3. Nada atado a un proveedor cloud concreto (no SQS, no DynamoDB, no servicios gestionados obligatorios).
- **Configuración** solo por variables de entorno / archivo, documentada y validada al arrancar (`omni config check`).
- **Modo de tenancy**: SaaS = muchos tenants; self-hosted = uno o pocos tenants con el mismo modelo de datos (no hay rama de código distinta).
- **Instalación self-hosted**: Docker Compose de producción en la Fase 4 y chart de Helm en la Fase 5.
- **Funciones exclusivas del operador SaaS** (billing, cuotas, panel de plataforma) detrás de feature flags/entitlements, desactivables en self-hosted.
- **Telemetría** saliente desactivada por defecto en self-hosted.
- **Migraciones** automáticas y compatibles hacia atrás (expand/contract), ejecutables con `omni migrate up`.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Solo SaaS | Más simple | Pierde clientes que exigen on-premise |
| Distribución self-hosted distinta (fork) | Personalizable | Doble mantenimiento |
| Un artefacto, dos modos (elegida) | Un solo código | Hay que disciplinar dependencias y config |

## Consecuencias
- Toda nueva dependencia de infraestructura requiere justificar que funciona en self-hosted.
- Hay que probar periódicamente una instalación limpia con el compose de producción.
- El hosting inicial del SaaS puede ser un PaaS sencillo; se decide en la Fase 4 (ver plan 06).

## Cómo se verifica
Job de CI que levanta el compose de producción desde cero y ejecuta los E2E de humo.
