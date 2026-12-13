# 0000 · Alcance del MVP y backlog de specs

**Estado:** Approved (Diego, 2026-12-05) · **Módulo dueño:** — (transversal) · **Fecha:** 2026-12-05

> Esta spec no describe una funcionalidad. Fija **qué es el MVP**, **qué queda fuera** y la **lista ordenada de specs** que lo construyen (§16), que es lo que la fila 11 del [playbook](../../docs/guides/PLAYBOOK_DESARROLLO.md) usa para decidir qué viene después. Cada línea del backlog se convierte en su propia spec con `/iniciar-spec` cuando llegue su turno (specs justo a tiempo, [NEXT_STEPS](../../docs/guides/NEXT_STEPS.md)).
> Las secciones de la plantilla que solo aplican a funcionalidades (contratos, datos, UX, tests concretos) se resumen como reglas que heredan todas las specs del backlog.

## 1. Problema

omni quiere ser una alternativa a Chatwoot que no repita sus fallos de fondo: mensajes y conversaciones duplicados, asignación que se desincroniza, automatizaciones sin orden ni rastro y lentitud con volumen ([chatwoot-issues.md](../../docs/research/chatwoot-issues.md), [02](../../docs/plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md)). Chatwoot tiene más de 200 funciones ([chatwoot-features.md](../../docs/research/chatwoot-features.md)); sin un corte claro, el proyecto no llega nunca a algo usable.

No hay cliente piloto. El proyecto lo financia Diego y puede seguir o pararse después del MVP, así que el MVP debe ser **un producto completo en sí mismo**, que se pueda ofrecer, y a la vez una base sobre la que seguir sin rehacer nada.

## 2. Objetivos / No objetivos

### Objetivos (= MVP comercial, salida de la Fase 4)
- Un equipo de **3 a 10 agentes** atiende a diario por **WhatsApp, Telegram, widget web y email** desde una bandeja única.
- Corrección bajo concurrencia demostrada con tests: un mensaje por evento del proveedor, una conversación activa por contacto e inbox, "Tomar" atómico, capacidad respetada, reglas sin duplicar acciones.
- Asignación automática con capacidad y cola de espera, automatizaciones con log visible, SLA básico, notificaciones, búsqueda y reportes básicos.
- Login con email y contraseña y con **OIDC genérico** (probado con Google y Keycloak); MFA.
- Interfaz en **español e inglés**, intercambiable por el usuario. Escritorio primero, versión móvil web básica.
- Se puede usar como **SaaS** (operado por Diego) o **instalar** con un Docker Compose de producción documentado (ADR-0026).
- Licencia AGPL-3.0 (servidor) y MIT (widget) antes de hacer público el repo (ADR-0027).

### Hitos intermedios
| Hito | Cuándo | Qué demuestra |
|---|---|---|
| **H1 · Plataforma** | Salida F1 (spec 0006) | Dos tenants en paralelo sin verse; login local; shell de la app en es/en |
| **H2 · Núcleo con simulador** | Salida F2 (spec 0016) | Un agente recibe, toma, responde y resuelve con el simulador; tests de duplicados, orden y colisión en verde |
| **H3 · Beta privada** | Specs 0017–0020 | WhatsApp + Telegram reales, login con Google, diagnóstico de webhooks. Primeras personas reales usándolo |
| **H4 · MVP** | Salida F4 (spec 0035) | Todo lo de "Objetivos" |

### No objetivos (fuera del MVP; candidatos a partir de la Fase 5)
Encuestas de satisfacción (CSAT) · campañas y mensajes masivos · API pública, tokens personales y webhooks salientes · canal API genérico · IA (sugerencias, resúmenes, base de conocimiento) · centro de ayuda · facturación, planes y cuotas · auditoría completa visible para el admin · roles personalizados · SAML, LDAP y SCIM · email con OAuth de Microsoft · voz y videollamadas · app móvil nativa · otros canales (Instagram, Messenger, SMS, LINE) · deshacer fusión de contactos y detección automática de duplicados · importación de contactos · helm chart. Lo que Chatwoot tiene y omni no hará nunca está en [chatwoot-features.md](../../docs/research/chatwoot-features.md) §0.

## 3. Actores, tenant y permisos
Los definidos en [JOURNEYS.md](../../docs/JOURNEYS.md): cliente final, agente, supervisor y admin. Roles del MVP: `admin`, `supervisor`, `agent` por membresía. **Usuarios globales**: un login puede pertenecer a varios tenants (decisión §14). El administrador de plataforma (SaaS) solo tiene herramientas de operación mínimas (alta de tenants y salud).

## 4. Flujos
Los journeys C1–C4, A1–A8, S1–S5 y D1–D7 de [JOURNEYS.md](../../docs/JOURNEYS.md) están todos en el MVP salvo lo marcado como fuera en §2. La columna "Journeys" del backlog (§16) dice qué spec los cubre.

## 5. Reglas de negocio e invariantes
Las de [DOMAIN_MODEL.md §11](../../docs/DOMAIN_MODEL.md#11-invariantes-transversales) y las ADR Accepted. Añadidas por esta spec:
- Un número de WhatsApp o un bot de Telegram solo puede estar en **una conexión activa de toda la plataforma** (decisión §14).
- La fusión de contactos es manual, auditada y sin deshacer en el MVP.

## 6. Concurrencia e idempotencia
Regla para todas las specs del backlog: cada invariante de unicidad o capacidad lleva un test de concurrencia contra PostgreSQL real (skill `/concurrency-test`). Las listas de tests mínimos por tema están en [chatwoot-issues.md §5](../../docs/research/chatwoot-issues.md#5-patrones-transversales-y-qué-entra-en-las-specs).

## 7. Contratos
Reglas comunes: contract-first OpenAPI (ADR-0017), errores `problem+json`, `409` para conflictos de versión, "Tomar" y `stale_conversation`, `422` de validación, `429` por rate limit. Eventos de dominio versionados en el outbox (DOMAIN_MODEL §10). Cada spec define los suyos.

## 8. Datos
Cada spec define sus tablas con `/db-migration` a partir de [DOMAIN_MODEL.md](../../docs/DOMAIN_MODEL.md) y llena su tabla "Referencia Chatwoot y mejoras" desde [chatwoot-data-model.md](../../docs/research/chatwoot-data-model.md).

## 9. UX
[UX_PRINCIPLES.md](../../docs/design/UX_PRINCIPLES.md). Todo texto de la interfaz pasa por i18n desde la spec 0006 (es y en, selector en el perfil). Wireframes de bandeja, conversación, ajustes de inbox y widget (tarea 0.9) antes de la spec 0015.

## 10. Observabilidad y auditoría
Desde la spec 0002: logs estructurados sin contenido de mensajes ni secretos, trazas OTel, métricas por cola. En el MVP la auditoría se limita al timeline de la conversación y a los eventos de seguridad (login, cambios de rol, fusiones); la auditoría completa es Fase 5.

## 11. Tests
Cada spec: unitarios, integración con Testcontainers, concurrencia donde haya invariantes, **aislamiento de tenant** para cada endpoint nuevo y E2E de su journey. Test de carga k6 nocturno desde la spec 0016.

## 12. Criterios de aceptación (del MVP)
- [ ] Dado el simulador enviando el mismo webhook 10 veces en paralelo, entonces hay 1 mensaje, 1 evento realtime y 1 ejecución de cada regla.
- [ ] Dados dos primeros mensajes simultáneos del mismo contacto por WhatsApp y por Telegram, entonces hay 1 conversación por inbox.
- [ ] Dados dos agentes que pulsan "Tomar" a la vez, entonces uno lo consigue y el otro recibe `409` con quién la tomó.
- [ ] Dados N workers de asignación en paralelo, entonces ningún agente supera su capacidad y, sin agentes en línea, la conversación espera en cola y se asigna al conectarse uno.
- [ ] Dado un agente de un tenant, entonces ningún endpoint, evento realtime ni búsqueda le devuelve datos de otro tenant.
- [ ] Un equipo atiende por WhatsApp, Telegram, widget y email desde la misma bandeja, con estados de entrega visibles.
- [ ] Un usuario entra con Google o Keycloak (OIDC) y con email + contraseña + MFA.
- [ ] La interfaz completa se puede cambiar entre español e inglés.
- [ ] Una instalación nueva con el Docker Compose de producción y la guía queda operativa sin pasos no documentados.
- [ ] El test de carga de 200 msg/s durante 10 min con el simulador pasa con los SLO definidos en la spec 0016.

## 13. Rollout
Repo privado hasta H3; `LICENSE` y apertura del repo antes de H4 (ADR-0027). Cada canal detrás de su variable de entorno (canales desactivados por defecto, PR #1).

## 14. Clarificaciones
- P: ¿Usuarios globales o por tenant? → R: **Globales** (User + Membership), un login en varios tenants. (Diego, 2026-12-05)
- P: ¿Número de WhatsApp único? → R: **Único entre conexiones activas de toda la plataforma**; al desconectarse queda libre. Igual para bots de Telegram. (Diego, 2026-12-05)
- P: ¿Fusión de contactos en el MVP? → R: **Sí, manual y auditada, sin deshacer**, en F4. (Diego, 2026-12-05)
- P: ¿Login externo? → R: **OIDC genérico por tenant, probado con Google y Keycloak**; añadir proveedores debe ser solo configuración. Entra antes de la beta privada (H3), no al final de F4. Email + contraseña desde F1. (Diego, 2026-12-05)
- P: ¿Email con OAuth? → R: **IMAP/SMTP + OAuth de Google para buzones** en el MVP; Microsoft después. (Diego, 2026-12-05)
- P: ¿Spec Kit? → R: No; flujo propio (ADR-0033 pasa a Accepted). (Diego, 2026-12-05)
- P: ¿Canales del MVP? → R: **Los cuatro**, en orden WhatsApp → Telegram → widget → email, con beta privada tras WhatsApp + Telegram. (Diego, 2026-12-05)
- P: ¿Cliente piloto? → R: **No hay.** MVP como producto ofrecible, diseñado para equipos de 3 a 10 agentes con WhatsApp como canal principal; después se decide si seguir. (Diego, 2026-12-05)
- P: ¿Qué queda fuera? → R: La lista de §2 "No objetivos". (Diego, 2026-12-05)
- P: ¿Self-hosted en el MVP? → R: **Sí**, Docker Compose de producción documentado. (Diego, 2026-12-05)
- P: ¿Idiomas? → R: **Español e inglés**, intercambiables por el usuario; escritorio primero con móvil web básico. (Diego, 2026-12-05)

## 15. Preguntas abiertas
No bloquean el backlog; las resuelve la spec indicada.
1. ~~Número visible de conversación o UUID corto~~ → resuelta en la spec 0011: número secuencial por empresa (`#1`, `#2`…) sin huecos.
2. Atributos personalizados: jsonb libre o tipados → spec 0024.
3. Soft delete o borrado real; retención → spec 0007 (contactos) y 0012 (mensajes).
4. Política al reabrir con el dueño desconectado → spec 0026.
5. Si `pending` y `snoozed` cuentan para la capacidad → spec 0026.
6. Ventana de 24 h de WhatsApp: estado de la identidad o cálculo desde el último entrante → spec 0018.
7. Hilos de email y deduplicación IMAP → spec 0022.
8. Si el supervisor edita reglas y SLA o solo los ve → spec 0028.
9. Hosting del SaaS → spec 0035.

## 16. Backlog ordenado de specs

Una línea por spec. **Deps** = specs que tienen que estar implementadas antes. IDs de funciones de [chatwoot-features.md](../../docs/research/chatwoot-features.md); journeys de [JOURNEYS.md](../../docs/JOURNEYS.md). Las specs de la misma fase sin dependencia entre sí se pueden hacer en cualquier orden.

### Fase 0 · Cierre
| # | Spec | Módulo | Qué define | Deps | Cubre |
|---|---|---|---|---|---|
| 0001 | `walking-skeleton` | platform | `cmd/omni` con `/healthz`, una migración, `GET /me` desde OpenAPI generado, pantalla React con el cliente Orval, Docker Compose, CI verde | — | tarea 0.12 |

### Fase 1 · Fundación de plataforma → H1
| # | Spec | Módulo | Qué define | Deps | Cubre |
|---|---|---|---|---|---|
| 0002 | `platform-foundation` | platform | `tx.WithTenant` + RLS, UUIDv7, errores problem+json, observabilidad, River, rate limit base, límites de módulos en CI | 0001 | — |
| 0003 | `identity-local-auth` | identity | Registro, confirmación de email, login, logout, recuperación de contraseña, sesiones con cookie + CSRF, Argon2id, sesiones activas, perfil | 0002 | I1, I5, I6 · A1 |
| 0004 | `tenancy-memberships` | tenancy | Tenants, membresías con roles admin/supervisor/agent, invitaciones, cambio de tenant, ajustes generales, primer admin en self-hosted | 0003 | T1–T4, T9 · D1 |
| 0005 | `tenant-isolation-suite` | platform | Suite de aislamiento (API, BD con RLS, caché, realtime) que toda spec posterior amplía | 0004 | MULTITENANCY_SECURITY §9 |
| 0006 | `web-shell-i18n` | web | Shell de 3 columnas, login, selector de tenant, `packages/ui` base, tema claro/oscuro, i18n es/en con selector | 0003, 0004 | T8 (base) |

### Fase 2 · Núcleo con mensajería fiable → H2
| # | Spec | Módulo | Qué define | Deps | Cubre |
|---|---|---|---|---|---|
| 0007 | `contacts` | contacts | Contactos, identidades por conexión, notas, bloqueo, historial, normalización de email/teléfono | 0004 | C1–C4, C7, C8 |
| 0008 | `inboxes-and-connections` | inboxes, integrations | Inboxes, miembros, conexiones con credenciales cifradas, unicidad de conexión activa, `reply_policy`, ventana de reapertura | 0004 | In1, In2, In6, In7, Ig1 |
| 0009 | `simulator-channel` | channels | Adaptador simulador con webhooks firmados e inyección de duplicados, desorden, retrasos y errores | 0008 | Ch1 |
| 0010 | `reliable-ingestion` | channels | `webhook_receipts`, ingesta idempotente con River, rate limit por conexión, ecos propios | 0007, 0009 | Wh4 (base), M14, M15 · C1 |
| 0011 | `conversation-lifecycle` | conversations | Una activa por contacto e inbox, estados y transiciones, reapertura, `seq`, `version`, timeline, leído/no leído, conversación saliente | 0010 | Cv2, Cv14, Cv17, In5 · C2, C3 |
| 0012 | `messaging` | messaging | Entrante, saliente y nota interna; `client_message_id`; envío por job; estados de entrega monótonos y `unknown`; reintento; adjuntos con URL prefirmada; tipos estructurados | 0011 | M1–M4, M6–M8, M12 · A4 |
| 0013 | `realtime-gateway` | realtime | WebSocket con suscripciones autorizadas por tenant e inbox, presencia y "escribiendo" en Valkey | 0011 | Cv15 |
| 0014 | `ownership-claim-transfer` | conversations | "Tomar" atómico, asignación manual, traspaso, participantes, aviso de colisión, `last_seen_seq`, agentes asignables | 0012, 0013 | A1, A6, Cv12, Cv21 · A2, A5, A6, S2 |
| 0015 | `agent-inbox-ui` | web | Bandeja con pestañas y conteos, filtros en URL, vista de conversación virtualizada, composer optimista, panel de contacto, paleta de comandos y atajos | 0006, 0012–0014, wireframes | Cv1, Cv5, Cv7–Cv9, Cv19 · A1, A4, A7, A8 |
| 0016 | `load-baseline` | platform | Test k6 nocturno (200 msg/s, 10 min) con el simulador y primeros SLO | 0012 | — |

### Fase 3 · Canales reales → H3 (beta privada) tras 0017–0020
| # | Spec | Módulo | Qué define | Deps | Cubre |
|---|---|---|---|---|---|
| 0017 | `connection-health-and-replay` | integrations, channels | Salud de conexión, caducidad de tokens, rotación de secretos, pantalla de diagnóstico de webhooks y replay | 0010, 0015 | In8, In9, Wh4 · D2 |
| 0018 | `channel-whatsapp` | channels | WhatsApp Cloud API: alta, verificación, plantillas, ventana de 24 h, media, estados, responder a un mensaje, salud del número | 0012, 0017 | Ch2–Ch4, M5, M11 · C1–C4, D2 |
| 0019 | `channel-telegram` | channels | Telegram Bot API con `secret_token`, alta del bot, media y estados | 0012, 0017 | Ch9 · D3 |
| 0020 | `auth-oidc` | identity | OIDC genérico por tenant (Google y Keycloak de referencia), proveedores configurables desde ajustes, mapeo de grupos a roles, forzar SSO | 0004, 0006 | I2 · D7 |
| 0021 | `channel-webchat` | channels, web | Widget ligero (MIT): apariencia, formulario previo, HMAC de identidad, dominios permitidos, SDK, adjuntos, disponibilidad | 0012, 0017 | Ch10, W1–W7 · D4 |
| 0022 | `channel-email` | channels | IMAP/SMTP + OAuth de Google para buzones, hilos por cabeceras, cita del hilo, HTML en iframe aislado, SPF/DKIM/DMARC | 0012, 0017, 0020 | Ch11, M13 · D5 |

### Fase 4 · Operación avanzada → H4 (MVP)
| # | Spec | Módulo | Qué define | Deps | Cubre |
|---|---|---|---|---|---|
| 0023 | `teams-and-availability` | teams, assignments | Equipos, disponibilidad manual y por presencia, desconexión automática, "acepta conversaciones" | 0013, 0014 | Tm1, Tm3–Tm5 · A1 |
| 0024 | `organize-conversations` | conversations, contacts | Etiquetas (conversación y contacto), prioridad, posponer, atributos personalizados, vistas guardadas, menciones | 0011 | Cv3, Cv4, Cv6, Cv10, Cv11, Cv13, C5, C6 · A5, A7 |
| 0025 | `contact-merge` | contacts | Fusión manual auditada; iniciar conversación desde el contacto | 0007, 0011 | C9, C10 · A8 |
| 0026 | `auto-assignment` | assignments | Round robin, menor carga, capacidad, cola de espera, drenado al conectarse, decisiones explicadas, reasignar al perder acceso, asignar a equipo | 0014, 0023 | A2–A5, A7, Tm2 · A3, S1, S4 |
| 0027 | `macros-and-canned` | automation | Respuestas predefinidas con variables, macros, acciones masivas, siguiente conversación automática | 0024 | M9, M10, Au5, Cv16 · A7 |
| 0028 | `automation-rules` | automation | Reglas por evento con AST tipado, acciones en lista blanca, orden, antibucles, idempotencia, dry-run, log visible; bienvenida y fuera de horario | 0024, 0026 | Au1–Au4, In3, In4 · S4, D6 |
| 0029 | `sla-and-auto-resolve` | automation | SLA básico (primera respuesta, resolución) con horario laboral; resolución automática por inactividad | 0028 | Au6, Cv18 · S1 |
| 0030 | `notifications` | notifications | Centro de notificaciones, tipos, preferencias, push web | 0014 | N1–N4 · A3, A5 |
| 0031 | `search` | conversations, contacts | Búsqueda full-text PostgreSQL por tenant con presupuesto de consultas | 0012 | Cv20, C2 · A8 |
| 0032 | `basic-reports` | analytics | Informe general, por agente, equipo e inbox; métricas en vivo | 0011, 0026 | An1–An3 · S5 |
| 0033 | `mfa` | identity | MFA TOTP con códigos de respaldo; forzar MFA por tenant | 0003 | I3, I4 · D7 |
| 0034 | `self-hosted-production` | platform | Docker Compose de producción, `omni config check`, backups, actualización y guía de instalación | 0002 (se puede empezar pronto) | T9 · ADR-0026 |
| 0035 | `saas-launch` | platform | Despliegue del SaaS, PITR, alertas sobre SLO, `LICENSE` y apertura del repo | 0034, 0016 | ADR-0026, ADR-0027 |

### Orden sugerido y paralelismo
- Camino crítico: 0001 → 0002 → 0003 → 0004 → 0007/0008 → 0009 → 0010 → 0011 → 0012 → 0013 → 0014 → 0015 → 0017 → 0018/0019 → **H3** → 0021 → 0022 → 0023 → 0026 → 0028 → 0029 → **H4**.
- Fuera del camino crítico (cuando haya hueco): 0005, 0006, 0016, 0020 (antes de H3), 0024, 0025, 0027, 0030–0034.
- Antes de 0015: wireframes y tokens (tareas 0.9 y 0.10). Antes de 0010: modelo de amenazas ligero (tarea 0.11).
