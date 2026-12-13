# Libredesk · análisis de brechas (solo comportamiento)

Fuente: README/ROADMAP públicos de `pdf3rn/libredesk` (derivado de LibreDesk, **AGPL-3.0**). Solo se describe qué hace; **no se porta código ni esquema** (misma regla que Chatwoot).

| Capacidad en Libredesk | Estado en omni | Dónde encaja |
|---|---|---|
| Bandeja compartida (email, chat, WhatsApp) | Bandeja + simulador; canales reales pendientes | 0015, 0017+ |
| Equipos, etiquetas, estados personalizados, atributos personalizados, posponer (snooze), búsqueda | Parcial (contactos, inboxes); resto pendiente | specs nuevas H3 |
| Macros / respuestas guardadas | Pendiente | spec nueva (quick replies con `/`) |
| Automatizaciones (reglas) y auto-asignación por capacidad | Pendiente | H3 |
| SLA, horario laboral | Pendiente | H3 |
| CSAT y analítica | Pendiente | H4 |
| Roles con permisos por acción, SSO/OIDC, 2FA | Roles base; SSO/2FA pendientes | seguridad |
| Registro de actividad (audit log) | Pendiente | seguridad |
| API + webhooks salientes | Pendiente | H3 |
| Centro de ayuda multilingüe | Fuera de MVP | Fase 5 |
| Asistente IA (chat con KB) + copiloto (borrador, resumen) con proveedores configurables, test de conexión | Fuera de MVP; diseño en `docs/AI_STRATEGY.md`, ADR-0015 | Fase 5 |
| Mensajes programados, borradores, idempotencia de envío | Idempotencia hecha (0012); resto pendiente | H3 |
| Fusión de contactos, portal del cliente | Pendiente | H4 |
| Telegram | Planeado | 0018 |

Ideas de UX a adoptar (comportamiento): configuración de IA con pantalla "probar conexión" antes de guardar; bandeja con vistas guardadas; macros aplicables con un clic.
