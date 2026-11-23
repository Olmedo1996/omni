# 01 · Consolidación de ideas y preguntas abiertas

## 0. Decisiones tomadas (23/11/2026)

| Tema | Decisión | ADR |
|---|---|---|
| Modelo de negocio | **SaaS operado por Diego + instalable en servidores de empresas** (self-hosted). Aún sin hosting elegido. | [0026](../adr/0026-deployment-saas-and-self-hosted.md) ✅ |
| Licencia | **Open source.** Recomendada: AGPL-3.0 para servidor y panel, MIT para el widget, con CLA. Pendiente de confirmar. | [0027](../adr/0027-license.md) |
| Referencias de UX | Solo inspiración de experiencia; **no se mencionan en el repositorio** ni se copia código, textos o assets. Notas privadas en `CLAUDE.local.md` y `docs/research/private/` (ignorados por git). | — |
| Canales iniciales | **Widget web → WhatsApp Cloud API → Email → Telegram**. | [0028](../adr/0028-initial-channels.md) ✅ |
| Conversaciones | Recomendado: una activa por contacto e inbox, reabrir si se resolvió hace < 7 días. | [0029](../adr/0029-one-active-conversation.md) |
| Quién responde | Recomendado: solo el asignado; "Tomar" explícito, traspaso y reasignación por supervisor, aviso de colisión. | [0030](../adr/0030-conversation-ownership.md) |
| Autenticación | **Múltiples métodos**: local, OIDC (Keycloak, Microsoft Entra ID/AD, Google), SAML y LDAP/AD, configurables por tenant. | [0031](../adr/0031-authentication-providers.md) ✅ |
| Dedicación | Variable, fuera del horario laboral. El roadmap se mide por criterios de salida, no por fechas. | — |

Pendiente de Diego: confirmar licencia (0027), 0029 y 0030, nombre definitivo del producto (provisional `omni`), nivel actual de Go.

## 1. Lo que quieres construir (resumen consolidado)

| Tema | Lo que dijiste / está en tus docs | Cómo lo interpreto en este plan |
|---|---|---|
| Producto | "Pasar Chatwoot a Go, pero mejorándolo, no copiarlo" | Reimplementación *limpia*: estudiamos el **comportamiento** de Chatwoot (funciones, flujos, quejas de usuarios) y diseñamos nuestra propia arquitectura y código. |
| UX/UI | Una UI más cómoda y productiva que la de Chatwoot | Principios de **experiencia** propios (layout de 3 columnas, rapidez, atajos de teclado, paleta de comandos, vistas/filtros, macros), con diseño visual propio sobre shadcn/ui. No copiar código ni assets (ver §4 licencias). |
| Backend | Go, hexagonal, monolito modular, DDD pragmático | Igual. Un solo módulo Go, varios procesos (`api`, `worker`, `realtime`). |
| Frontend | Vite + React + TS, "módulos como hexagonal" | Frontend **por features** con API pública por feature y reglas de dependencia verificadas por lint (ver [04](04_ESTRUCTURA_REPO_MODULAR.md)). |
| Problemas a resolver | Mensajes duplicados / múltiples entradas, race conditions, lock de conversación, enrutamiento de asignación, reglas automáticas | Cada uno tiene diseño concreto en [02](02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md). |
| Escala | "Millones de mensajes", multihilo, concurrencia, que no se caiga por código, eficiente en recursos | Diseño de ingestión barata + colas con backpressure + aislamiento de fallos (ver [03](03_ARQUITECTURA_ESCALA_SEGURIDAD.md)). |
| Clientes objetivo | Grandes compañías, producto propio | Implica: SSO/SAML, auditoría, aislamiento de tenants probado, SLAs, exportación/borrado de datos, y posiblemente despliegue dedicado. |
| Equipo | Hoy tú solo; quizá otro desarrollador más adelante | Estructura y contratos pensados para trabajo paralelo sin bloqueos; CODEOWNERS por módulo. |
| Forma de trabajar | Con Claude Code en tu ordenador, y aprender en el proceso | Guía didáctica en [05](05_GUIA_CLAUDE_CODE.md) y toda la configuración ya incluida en este repo. |
| IA | RAG, pgvector, sugerencias con humano en el bucle | Se mantiene como fase posterior; el núcleo no depende de IA. |

## 2. Lo que ya está bien decidido en tus docs (y mantengo)

- Monolito modular + hexagonal, sin microservicios al inicio.
- PostgreSQL como fuente de verdad; pgx + sqlc + goose.
- Multi-tenant con esquema compartido + `tenant_id` + RLS como defensa en profundidad.
- Outbox/Inbox, idempotencia por proveedor, adaptadores de canal con interfaces pequeñas por capacidad.
- OpenAPI + Orval, TanStack Router/Query, shadcn/ui, RHF + Zod, Zustand limitado.
- OpenTelemetry + Sentry + Prometheus/Grafana/Loki/Tempo.
- Spec-driven + agentes con roles y Definition of Ready/Done.

Tus docs son sólidos. Lo que les falta es **orden de ejecución, decisiones cerradas y detalles de implementación** de los problemas difíciles. Eso es lo que añade este plan.

## 3. Preguntas abiertas y decisiones pendientes

Las marcadas con ⭐ bloquean el inicio; el resto se pueden decidir durante la Fase 0 o más adelante. Para cada una doy mi recomendación para que puedas responder "sí, de acuerdo" si te vale.

### 3.1 Producto y negocio

| # | Pregunta | Mi recomendación | Por qué importa |
|---|---|---|---|
| P1 ✅ | ¿SaaS que tú operas, software self-hosted para empresas, o ambos? | **Ambos** (decidido, ADR-0026). | Cambia licencia, tenancy, modelo de despliegue y prioridades (billing vs instalador). |
| P2 ✅ | ¿Licencia? | **Open source** (decidido). Licencia concreta recomendada: AGPL-3.0 (ver ADR-0027). | Riesgo legal y de reputación al venderlo a grandes empresas. |
| P3 ✅ | ¿Cuáles son los primeros canales? (decidido: widget, WhatsApp, email, Telegram; ADR-0028) | **Widget web (live chat) + WhatsApp Cloud API**. El widget lo controlas 100% (ideal para probar todo); WhatsApp es el que piden las empresas en LatAm/España y tiene reglas difíciles (ventana de 24 h, plantillas). Email como 3º. | Define la Fase 3 y el modelo de conversación. |
| P4 | ¿Mercado/idioma inicial? | Español + inglés con i18n desde el día 1 (barato al inicio, caro después). | Textos de UI, plantillas, formatos de fecha. |
| P5 | ¿Escala del primer cliente grande "soñado"? (agentes concurrentes, mensajes/día) | Diseñar para **500 agentes concurrentes y 5 M mensajes/día por instalación**, probar con carga a 2× eso. | Da números concretos a las pruebas de carga (ver [03 §2](03_ARQUITECTURA_ESCALA_SEGURIDAD.md#2-qué-pasa-cuando-llegan-millones-de-mensajes)). |
| P6 | ¿Apps móviles para agentes? | No en el MVP. PWA responsive + notificaciones push web. Apps nativas más adelante con la misma API. | Evita un tercer frontend al inicio. |
| P7 | ¿Nombre del producto/repo? | Elige uno corto; en el plan uso `omni` como nombre provisional. | Nombres de módulos Go, dominio, paquetes npm. |

### 3.2 Comportamiento del dominio (decisiones que Chatwoot resuelve de forma ambigua)

| # | Pregunta | Mi recomendación |
|---|---|---|
| D1 ⭐ | ¿Puede un contacto tener varias conversaciones abiertas en el mismo inbox? | **No por defecto** (una abierta por contacto+inbox, garantizado con índice único parcial). Configurable por inbox para email (un hilo = una conversación). |
| D2 | Cuando llega un mensaje a una conversación resuelta, ¿se reabre o se crea otra? | **Reabrir si se resolvió hace < N días** (configurable, p. ej. 7); si no, nueva conversación. Chatwoot lo tiene como "lock to single conversation"; aquí lo hacemos explícito. |
| D3 ⭐ | ¿Solo el agente asignado puede responder? | Configurable por inbox: `open` (cualquiera con acceso), `assignee_only`, `assignee_or_supervisor`. Por defecto `open` + aviso de colisión en tiempo real (ver [02 §3](02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#3-lock-de-conversación-y-colisión-de-agentes)). |
| D4 | ¿Varios agentes colaborando en una conversación? | Un **dueño** (assignee) + **participantes** (pueden leer/escribir notas internas). |
| D5 | ¿Qué cuenta como "carga" para la capacidad de un agente? | Conversaciones `open` asignadas (no `pending` ni `snoozed`). Ponderable por canal más adelante (chat cuenta más que email). |
| D6 | ¿Qué pasa con las conversaciones asignadas cuando un agente se desconecta? | Configurable: mantener (por defecto), o devolver a la cola tras X minutos offline. |
| D7 | ¿Fusión de contactos automática? | **Nunca automática** por nombre. Sugerida por coincidencia de email/teléfono verificados, confirmada por humano, reversible y auditada. |
| D8 | Retención de mensajes y adjuntos | Por plan/tenant (p. ej. 1, 3, 7 años o indefinido) + borrado/exportación por contacto (RGPD). |

### 3.3 Técnicas

| # | Pregunta | Mi recomendación |
|---|---|---|
| T1 ✅ | ¿Autenticación propia o proveedor externo? (decidido: multi-proveedor, ADR-0031) | Sesiones propias seguras para el MVP (Argon2id, cookies HttpOnly, MFA TOTP en Fase 5) **diseñando para SSO** (OIDC/SAML) desde el modelo de datos. Para SAML empresarial evalúa una librería madura o un IdP (Zitadel/Keycloak/WorkOS) mediante ADR. |
| T2 ⭐ | ¿Sistema de jobs? | **River** (cola sobre PostgreSQL, encolado transaccional con pgx). Elimina Redis como dependencia crítica de los jobs y hace que el "outbox" sea trivial. Ver [03 §4](03_ARQUITECTURA_ESCALA_SEGURIDAD.md#4-colas-outbox-y-backpressure). |
| T3 | ¿Contract-first o code-first en OpenAPI? | **Contract-first**: escribes el YAML, generas el servidor Go con `oapi-codegen` (modo *strict*) y el cliente con Orval. Es lo que permite al frontend trabajar con mocks antes de que exista el backend. |
| T4 | IDs | **UUIDv7** (ordenados por tiempo: índices compactos, ordenables, no adivinables). |
| T5 | ¿Dónde se ejecuta en producción? | Contenedores en un proveedor con PostgreSQL gestionado (p. ej. Railway/Render/Fly al inicio, AWS/GCP para enterprise). Decide en Fase 4–5, no ahora. |
| T6 | ¿Gestor de versiones de herramientas? | `mise` para fijar Go/Node/pnpm por repo. |
| T7 | ¿Monorepo? | Sí: un repo con Go en la raíz y `web/` como workspace pnpm. |

### 3.4 Sobre ti y el equipo

| # | Pregunta | Por qué |
|---|---|---|
| E1 | ¿Cuántas horas por semana le dedicarás? | Para dimensionar fases realistas (el roadmap asume ~15–20 h/semana). |
| E2 | ¿Nivel actual en Go y en React? | Si Go es nuevo, la Fase 0 incluye un mini-proyecto de aprendizaje con Claude en modo *Learning*. |
| E3 | ¿Cuándo podría entrar otra persona y en qué parte? | Para priorizar qué contratos congelar primero (frontend suele ser lo más fácil de paralelizar). |
| E4 | ¿Plan de Claude que usas? | Afecta cuántas sesiones en paralelo y qué modelo usar por defecto. |

## 4. Licencias (importante antes de abrir el código de nadie)

- **Chatwoot**: núcleo con licencia MIT, pero la carpeta `enterprise/` tiene licencia propia. Estudia funcionalidad y documentación; si lees código, que sea para entender comportamiento, no para portar líneas.
- **Otras referencias de UX**: se usan solo como inspiración de experiencia (flujos, atajos, organización de pantallas), nunca como fuente de código, textos ni assets. Las notas sobre productos de referencia de UX se guardan en `docs/research/private/` (ignorado por git) y `CLAUDE.local.md`, no en el repositorio.
- Guarda en `docs/research/` la evidencia de cada comportamiento que reproduces (URL de documentación, captura, issue), separando hechos de suposiciones. Es tu "procedencia" si un cliente grande pregunta.
