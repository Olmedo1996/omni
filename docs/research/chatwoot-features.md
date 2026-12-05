# Inventario funcional de Chatwoot por módulo de omni (tarea 0.3)

> **Versión de referencia:** Chatwoot **v4.20.3** (copia local de solo lectura en `CHATWOOT_REF_DIR`). Todas las referencias `ruta:línea` son relativas a esa copia y a ese tag (`@v4.20.3`).
> **Fecha:** 2026-12-05 · **Autor:** subagente `researcher` · **Estado:** borrador para revisión de Diego.
>
> **Fuentes leídas:** `config/routes.rb` (completo), `config/features.yml` (completo), `config/integration/apps.yml`, modelos `conversation.rb`, `message.rb`, `inbox.rb`, `contact.rb`, `account.rb`, `account_user.rb`, `automation_rule.rb`, `macro.rb`, `campaign.rb`, `notification.rb`, `webhook.rb`, `custom_filter.rb`, `custom_attribute_definition.rb`, `working_hour.rb`, `assignment_policy.rb`, `channel/*.rb` (web_widget, whatsapp, email, telegram, api, facebook_page, instagram, line, sms, twilio_sms, twitter_profile, tiktok), `app/policies/conversation_policy.rb`, `app/listeners/automation_rule_listener.rb`, `app/services/whatsapp/incoming_message_base_service.rb` e `incoming_message_service_helpers.rb`, `app/services/auto_assignment/inbox_round_robin_service.rb`, `app/models/concerns/auto_assignment_handler.rb`, `app/controllers/webhooks/telegram_controller.rb`, `app/controllers/api/v1/accounts/conversations/assignments_controller.rb`, rutas del dashboard (`app/javascript/dashboard/routes/dashboard/dashboard.routes.js`, `conversation/conversation.routes.js`, `settings/settings.routes.js` y las rutas de `conversationWorkflow`, `security`, `data`, `templates`, `profile`), `app/javascript/dashboard/helper/commandbar/actions.js`.
>
> **No leído:** `enterprise/` (otra licencia; las funciones enterprise se listan solo por su ruta o flag visible fuera de esa carpeta y se marcan **(enterprise)**), `swagger/` en detalle, el código del widget en `app/javascript/widget/` (su comportamiento se infiere de las rutas `api/v1/widget` y del modelo del canal), servicios de envío por canal, jobs y la mayoría de controladores.
>
> **Modelo de datos:** no se repite aquí. Tablas, relaciones y constraints están en [`chatwoot-data-model.md`](chatwoot-data-model.md).

## 0. Resumen

- Se inventariaron **210 funciones** visibles al usuario o de API, agrupadas en los 17 módulos de omni más dos grupos sin módulo propio (campañas y centro de ayuda).
- Clasificación: **MVP 108 · Después 93 · Nunca 9**.
- El MVP coincide con las fases 1–4: núcleo de bandeja y conversación, 4 canales (WhatsApp Cloud API, Telegram, widget, email IMAP/SMTP) + simulador, asignación automática con capacidad (premium en Chatwoot, base en omni), automatizaciones, macros, SLA básico (enterprise en Chatwoot), notificaciones, búsqueda PG y reportes básicos.
- Quedan para después: resto de canales, campañas, centro de ayuda, CSAT, API pública y webhooks salientes, IA, billing, auditoría completa, empresas, import/export.
- **Nunca:** proveedores intermedios redundantes (360dialog, WhatsApp vía Twilio), X/Twitter, Dialogflow, videollamadas, un CRM concreto, búsqueda con motor externo y el resumen anual.
- Muchas filas MVP son pequeñas (un toggle, un endpoint); el peso real está en conversaciones, mensajería, canales y asignación.
- Puntos débiles de Chatwoot que afectan al MVP (§3): dedup con Redis, find-or-create sin constraint, round-robin en Redis, asignación en callbacks, sin "Tomar" atómico, token de bot en la URL del webhook, PII en logs.

## 1. Criterios de clasificación

| Prioridad | Significado aquí |
|---|---|
| **MVP** | Necesaria para el **MVP comercial al salir de la Fase 4** (fases 1–4 de `docs/plan/06_ROADMAP_FASES.md`): un equipo piloto opera a diario con WhatsApp + Telegram + widget + email, asignación automática, reglas y SLOs. Incluye funciones que omni añade y Chatwoot no tiene (marcadas "— (omni)"). |
| **Después** | Fases 5–7 (SaaS/enterprise, IA, escala) o backlog sin fase. Se indica la fase cuando el roadmap la nombra. |
| **Nunca** | No lo haremos, o lo resolvemos de otra forma (se explica en la nota). |

Reglas aplicadas: decisiones vigentes de Diego (canales en orden ADR-0028; una conversación activa ADR-0029; respuesta abierta + "Tomar" ADR-0030; solo PostgreSQL + Valkey + S3 genérico ADR-0032/0026; IA con humano en el bucle y después del MVP ADR-0015; simulador ADR-0025; auth ADR-0031). Una función enterprise de Chatwoot puede ser MVP en omni si el roadmap la pone en F4 (capacidad, SLA básico).

Columnas: **Ref** = `ruta:línea @v4.20.3`. **Nota** = qué cambia en omni, ADR aplicable o motivo del "Nunca".

---

## 2. Inventario por módulo de omni

### 2.1 identity

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| I1 | Login local, confirmación de email y recuperación de contraseña | Sesión por token con confirmación de cuenta y reenvío, reset de contraseña | `config/routes.rb:3-11` | MVP | F1. Sesión de servidor con cookie HttpOnly + CSRF (ADR-0020), Argon2id. |
| I2 | Login con proveedor externo | Callback OAuth (p. ej. Google) en el mismo flujo de sesión | `config/routes.rb:8` | MVP | F4 como **OIDC genérico por tenant** (ADR-0031), no solo Google. |
| I3 | MFA TOTP con códigos de respaldo | Alta, verificación, baja y regeneración de códigos | `config/routes.rb:563-567` | MVP | F4 (ADR-0031). |
| I4 | Forzar MFA en la cuenta | Ajuste de cuenta que obliga a MFA | `app/models/account.rb:63`, `app/javascript/dashboard/routes/dashboard/settings/security/security.routes.js:5-6` | MVP | F4, por tenant. |
| I5 | Sesiones activas y dispositivos de confianza | El usuario lista y revoca sesiones; olvida dispositivos | `config/routes.rb:568-569` | MVP | Sencillo con sesiones de servidor. |
| I6 | Perfil de usuario | Nombre, avatar, idioma, cuenta activa | `config/routes.rb:551-557` | MVP | F1. |
| I7 | Token de acceso personal para API | Regenerar token de API del usuario | `config/routes.rb:559` | Después | F5 con la API pública; tokens con alcance y caducidad. |
| I8 | SSO SAML **(enterprise)** | Configuración SAML por cuenta e inicio SAML | `config/routes.rb:155-157,549`, `config/features.yml:213-216` | Después | F5 (ADR-0031). LDAP y SCIM también F5 (no existen en Chatwoot). |

### 2.2 tenancy

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| T1 | Crear cuenta (tenant) | Registro de cuenta nueva | `config/routes.rb:52` | MVP | F1. Tenant siempre de la sesión, nunca del payload. |
| T2 | Ajustes generales de cuenta | Nombre, idioma, dominio de correo entrante, email de soporte, zona horaria de informes | `app/models/account.rb:5-17,57-61` | MVP | F1/F4. |
| T3 | Usuario en varias cuentas | Un usuario pertenece a N cuentas y cambia la activa | `config/routes.rb:557`, `app/models/account_user.rb:26` | MVP | F1 (memberships). |
| T4 | Agentes: invitar, roles administrador/agente | Alta, edición y baja de miembros con dos roles fijos | `config/routes.rb:80-82`, `app/models/account_user.rb:36` | MVP | F1. Añadimos rol **supervisor** (reasigna siempre, ADR-0030). |
| T5 | Alta masiva de agentes | Crear varios agentes de una vez | `config/routes.rb:81` | Después | Útil para onboarding grande; SCIM en F5 lo cubre mejor. |
| T6 | Roles personalizados **(enterprise)** | Permisos granulares (p. ej. gestionar solo no asignadas, contactos) | `config/routes.rb:186`, `config/features.yml:147-150`, `app/javascript/dashboard/routes/dashboard/conversation/conversation.routes.js:6-12` | Después | F5. Diseñar permisos de forma que se pueda extender sin migrar roles. |
| T7 | Feature flags por cuenta | Bitset de funciones activables por cuenta | `config/features.yml:1-16`, `app/models/account.rb:9-10` | Después | F5 como entitlements por plan (ADR-0026). En MVP, config estática. |
| T8 | Onboarding guiado | Datos de la cuenta y creación del primer inbox | `app/javascript/dashboard/routes/dashboard/dashboard.routes.js:44-59` | MVP | Mínimo: crear el primer inbox (simulador/WhatsApp). |
| T9 | Alta del primer administrador en self-hosted | Pantalla de instalación inicial | `config/routes.rb:870-873` | MVP | F4 con el compose de producción (ADR-0026). |
| T10 | Panel de operador de la instancia (super admin) | Gestión de cuentas, usuarios, configuración de instalación, bots y apps de plataforma, estado de instancia | `config/routes.rb:815-868` | Después | F5 "panel de plataforma" tras flag (ADR-0026). |
| T11 | Suplantación de usuario | El super admin entra como un usuario | `config/routes.rb:835-836` | Después | Solo con consentimiento/registro visible en auditoría (F5). |
| T12 | Platform API | Crear cuentas, usuarios y bots por API (revendedores) | `config/routes.rb:679-701` | Después | F5. |
| T13 | Suspensión de cuenta | Motivos spam/impago/otro y pantalla de cuenta suspendida | `app/models/account.rb:40`, `app/javascript/dashboard/routes/dashboard/dashboard.routes.js:60-67` | Después | F5 con billing. |
| T14 | Quitar marca | Ocultar marca en widget/emails (premium) | `config/features.yml:35-38` | Después | F5 como entitlement. |

### 2.3 contacts

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| C1 | Lista y CRUD de contactos | Listar, ver, crear, editar, borrar; avatar | `config/routes.rb:279-291` | MVP | F2. Paginación por cursor. |
| C2 | Búsqueda de contactos | Por nombre, email, teléfono, identificador | `config/routes.rb:282`, `app/models/contact.rb:34` | MVP | FTS/trigram en PG por tenant. |
| C3 | Identidades por canal | Un contacto tiene una identidad por inbox (id externo del canal) | `app/models/inbox.rb:67-68`, `config/routes.rb:294` | MVP | `contact_identities` con `UNIQUE (tenant_id, channel_connection_id, external_id)` (02 §2). Chatwoot exige email/teléfono únicos por cuenta (`app/models/contact.rb:51-56`); omni no asume unicidad global (DOMAIN_MODEL §4). |
| C4 | Notas del contacto | Notas internas en la ficha | `config/routes.rb:296` | MVP | F2/F4. |
| C5 | Etiquetas de contacto | Añadir/listar etiquetas | `config/routes.rb:295` | MVP | F4, operaciones idempotentes add/remove (02 §2E). |
| C6 | Atributos personalizados de contacto | Definiciones tipadas (texto, número, moneda, %, enlace, fecha, lista, checkbox) con regex | `app/models/custom_attribute_definition.rb:5-17,48-49`, `config/routes.rb:289,353` | MVP | F4. Validación por tipo en servidor. |
| C7 | Bloquear contacto | Los mensajes de un contacto bloqueado se descartan | `app/models/contact.rb:9`, `app/services/whatsapp/incoming_message_base_service.rb:43` | MVP | Registrar el descarte como métrica, sin contenido. |
| C8 | Historial de conversaciones del contacto | Conversaciones previas en el panel lateral | `config/routes.rb:293` | MVP | F2. |
| C9 | Fusionar contactos | Fusión manual de dos contactos | `config/routes.rb:73-75` | MVP | Explícita y auditable, con historial (DOMAIN_MODEL §4). Imprescindible al tener WhatsApp + email. Deshacer: Después. |
| C10 | Iniciar conversación desde el contacto | Elegir inbox disponible y crear conversación saliente | `config/routes.rb:288,294` | MVP | Necesario para plantillas de WhatsApp fuera de la ventana de 24 h. |
| C11 | Filtros avanzados y segmentos guardados | Filtro por atributos y vistas guardadas de contactos | `config/routes.rb:283`, `app/models/custom_filter.rb:23` | Después | F5. |
| C12 | Importar contactos | CSV con validación, reintento, abandono y filas rechazadas | `config/routes.rb:284,307-319`, `app/javascript/dashboard/routes/dashboard/settings/data/data.routes.js:7-36` | Después | Ver pregunta 3. |
| C13 | Exportar contactos | Exportación asíncrona con descarga y reejecución | `config/routes.rb:285,301-306` | Después | F5 (exportación por contacto y por tenant). |
| C14 | Adjuntos del contacto | Todos los ficheros intercambiados con el contacto | `config/routes.rb:297` | Después | — |
| C15 | Tipo de contacto | Visitante / lead / cliente | `app/models/contact.rb:10,72` | Después | Se puede modelar como atributo. |
| C16 | Empresas | Empresas con contactos, conversaciones, notas y atributos | `config/routes.rb:256-278`, `config/features.yml:232-234` | Después | B2B; backlog. |
| C17 | Enriquecimiento de empresa **(enterprise)** | Completa datos de empresa automáticamente | `config/routes.rb:276`, `config/features.yml:298-302` | Después | Backlog, con proveedor externo y consentimiento. |
| C18 | Geolocalización por IP | Ubicación del contacto a partir de su IP | `config/features.yml:32-34`, `app/models/contact.rb:66` | Después | Privacidad: opt-in del tenant. |
| C19 | Contactos activos ahora | Visitantes conectados al widget | `config/routes.rb:281` | Después | Requiere presencia del visitante en Valkey. |
| C20 | Llamar al contacto **(enterprise)** | Llamada saliente desde la ficha | `config/routes.rb:298` | Después | Voz: backlog sin fase. |

### 2.4 teams

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| Tm1 | Equipos y miembros | CRUD de equipos, alta/baja de miembros | `config/routes.rb:411-418` | MVP | F4. |
| Tm2 | Auto-asignación dentro del equipo | Si la conversación tiene equipo, solo se eligen miembros del equipo con capacidad, si el equipo lo permite | `app/models/concerns/auto_assignment_handler.rb:43-56` | MVP | F4, en la estrategia de asignación. |
| Tm3 | Disponibilidad del agente | En línea / ocupado / desconectado | `app/models/account_user.rb:11,37`, `config/routes.rb:554` | MVP | F4. Presencia en Valkey + estado consolidado en PG (02 §4). |
| Tm4 | Desconexión automática | Pasa a desconectado al cerrar sesión/perder conexión | `app/models/account_user.rb:9`, `config/routes.rb:555` | MVP | Con histéresis para no "parpadear" (02 §4). |
| Tm5 | Acepta conversaciones | El agente se excluye de la auto-asignación sin desconectarse | `app/models/account_user.rb:5-6`, `config/routes.rb:556` | MVP | F4. |

### 2.5 inboxes

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| In1 | CRUD de inbox | Crear, editar, borrar inbox con avatar | `config/routes.rb:356-362` | MVP | F2. Inbox separado de `channel_connection` (DOMAIN_MODEL §5). |
| In2 | Miembros del inbox | Agentes con acceso al inbox | `config/routes.rb:390-395`, `app/models/inbox.rb:70-71` | MVP | F2. Es la base de visibilidad (ADR-0030). |
| In3 | Mensaje de bienvenida | Mensaje automático al iniciar conversación | `app/models/inbox.rb:17-18` | MVP | F4, idempotente por conversación. |
| In4 | Horario laboral y mensaje fuera de horario | Horario por día, zona horaria y respuesta automática fuera de horario | `app/models/inbox.rb:21-24`, `app/models/working_hour.rb:5-40` | MVP | F4. También alimenta SLA. |
| In5 | Una sola conversación por contacto | Opción por inbox de reutilizar siempre la última conversación | `app/models/inbox.rb:19`, `app/services/whatsapp/incoming_message_base_service.rb:120-125` | MVP | **Por defecto** en omni y garantizada con índice único parcial; reapertura con ventana N días (ADR-0029). |
| In6 | Permitir mensajes tras resolver | Si el cliente puede seguir escribiendo en una conversación resuelta (widget) | `app/models/inbox.rb:8` | MVP | Encaja con la política de reapertura de ADR-0029. |
| In7 | Nombre del remitente | Nombre amable (agente) o profesional (empresa) en salida | `app/models/inbox.rb:22,83` | MVP | Afecta sobre todo a email. |
| In8 | Salud del inbox/canal | Endpoint de estado del canal (p. ej. calidad del número de WhatsApp) | `config/routes.rb:365`, `app/models/channel/whatsapp.rb:10-12` | MVP | F3, módulo `integrations` (02 §6). |
| In9 | Rotar secretos | Regenerar secreto y token HMAC del inbox | `config/routes.rb:367-368` | MVP | Rotación con periodo de gracia. |
| In10 | Pedir email al visitante | El inbox solicita email para continuidad | `app/models/inbox.rb:16` | Después | Ligado a continuidad por email (W11). |
| In11 | Plantilla de email con marca | Layout de email personalizado | `config/routes.rb:355`, `config/features.yml:123-125` | Después | — |
| In12 | Portal de ayuda asociado | Inbox enlazado a un portal | `app/models/inbox.rb:29,62` | Después | Con el centro de ayuda. |

### 2.6 channels

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| Ch1 | Canal simulador — (omni) | No existe | — | MVP | F2, ADR-0025: webhooks firmados con duplicados, desorden, retrasos y errores inyectables. |
| Ch2 | WhatsApp Cloud API (alta manual) | Alta con credenciales, verificación de webhook y alta automática del webhook | `app/models/channel/whatsapp.rb:25-46`, `config/routes.rb:455-461,758-759` | MVP | F3, primer canal (ADR-0028). Webhook resuelto por token opaco, no por número (§3). |
| Ch3 | Plantillas de WhatsApp | Sincroniza y lista plantillas por inbox; pantalla global de plantillas con filtros | `config/routes.rb:360,363`, `app/models/channel/whatsapp.rb:7-8,43`, `app/javascript/dashboard/routes/dashboard/settings/templates/Index.vue:26-49` | MVP | F3. Sincronización como job, nunca dentro de una transacción. |
| Ch4 | Salud del número de WhatsApp | Guarda estado/calidad del número y errores | `app/models/channel/whatsapp.rb:10-12` | MVP | F3, alerta antes de bloqueo. |
| Ch5 | Coexistencia con la app de WhatsApp Business | Importa como salientes los mensajes enviados desde el móvil (ecos) | `app/services/whatsapp/incoming_message_base_service.rb:20-25,101-105,164-176` | Después | Verificar en doc oficial de Meta al integrar el canal. |
| Ch6 | Alta guiada (embedded signup) de WhatsApp | Flujo OAuth de Meta para conectar el número | `config/routes.rb:456`, `config/features.yml:270-273` | Después | Exige ser proveedor tecnológico de Meta. |
| Ch7 | WhatsApp vía 360dialog | Proveedor "default" alternativo | `app/models/channel/whatsapp.rb:33-34` | **Nunca** | Solo Cloud API directa (ADR-0028); un BSP intermedio añade coste y otra API. |
| Ch8 | Llamadas de WhatsApp **(enterprise)** | Aceptar, rechazar, grabar llamadas | `config/routes.rb:339-350,369-383` | Después | Voz: backlog sin fase. |
| Ch9 | Telegram | Bot por token, webhook, envío de texto y adjuntos | `app/models/channel/telegram.rb:17-40`, `config/routes.rb:756` | MVP | F3, con `secret_token` (ADR-0028); el token del bot no va en la URL (§3). |
| Ch10 | Widget web | Chat embebible en la web del cliente | `app/models/channel/web_widget.rb:1-60`, `config/routes.rb:575-606` | MVP | F3. Detalle en §2.6.1. |
| Ch11 | Email IMAP/SMTP | Buzón propio por IMAP y salida por SMTP | `app/models/channel/email.rb:1-60` | MVP | F3. Threading por `Message-ID`/`References`, HTML en iframe sandbox (ADR-0028). |
| Ch12 | Email con OAuth (Microsoft, Google) | Conectar buzón por OAuth | `config/routes.rb:433-439` | Después | Ver pregunta 1: puede hacer falta en el MVP si el piloto usa Microsoft 365. |
| Ch13 | Email por reenvío | Dirección de reenvío propia por inbox | `app/models/channel/email.rb:7,35,58` | Después | Necesita infraestructura de correo entrante. |
| Ch14 | Canal API genérico | Inbox alimentado por API, con webhook de salida y HMAC | `app/models/channel/api.rb:1-40` | Después | F5 junto a la API pública. |
| Ch15 | Facebook Messenger | Página de Facebook | `app/models/channel/facebook_page.rb:1-25` | Después | F5 (roadmap). |
| Ch16 | Instagram | Mensajes directos de Instagram | `app/models/channel/instagram.rb:1-25`, `config/routes.rb:441-445,760-761` | Después | F5. |
| Ch17 | TikTok | Mensajes de TikTok Business | `app/models/channel/tiktok.rb:1-25`, `config/routes.rb:447-449,762` | Después | Backlog. |
| Ch18 | LINE | Canal LINE | `app/models/channel/line.rb:1-25`, `config/routes.rb:755` | Después | F5. |
| Ch19 | SMS genérico | Proveedor SMS con webhook y secreto | `app/models/channel/sms.rb:1-25`, `config/routes.rb:757` | Después | F5. |
| Ch20 | SMS vía Twilio | SMS con Twilio, estados de entrega por callback | `app/models/channel/twilio_sms.rb:1-30`, `config/routes.rb:783-786` | Después | F5, un adaptador más (ADR-0007). |
| Ch21 | WhatsApp vía Twilio | El mismo canal Twilio con medio WhatsApp | `app/models/channel/twilio_sms.rb:12` | **Nunca** | Redundante con Cloud API directa. |
| Ch22 | X/Twitter | Mensajes directos y tuits | `app/models/channel/twitter_profile.rb:1-25`, `config/routes.rb:753-754` | **Nunca** | API de pago y cambiante; ningún cliente lo pide. |
| Ch23 | Canal de voz **(enterprise)** | Llamadas telefónicas por Twilio | `config/features.yml:178-181`, `config/routes.rb:787-794` | Después | Backlog sin fase. |

#### 2.6.1 Widget (parte del canal widget, módulo `channels`)

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| W1 | Apariencia | Color, título, eslogan, tiempo de respuesta esperado | `app/models/channel/web_widget.rb:13-18,58` | MVP | Tokens de diseño propios. |
| W2 | Formulario previo al chat | Campos configurables con obligatoriedad y regex | `app/models/channel/web_widget.rb:10-11,34-40` | MVP | Validación también en servidor. |
| W3 | Verificación de identidad (HMAC) | Identifica al usuario logado; puede ser obligatoria | `app/models/channel/web_widget.rb:9-10,47-48` | MVP | F3 (roadmap). |
| W4 | Dominios permitidos | Restringe dónde se puede cargar el widget | `app/models/channel/web_widget.rb:6` | MVP | Comprobación de origen en servidor. |
| W5 | SDK: identificar usuario y atributos | Asignar usuario, atributos de contacto y conversación desde la web | `config/routes.rb:581-596` | MVP | API pequeña y versionada. |
| W6 | Adjuntos, emojis y fin de conversación por el cliente | Funciones activables del widget | `app/models/channel/web_widget.rb:50-56`, `config/routes.rb:576,588` | MVP | Adjuntos a S3 con URL prefirmada. |
| W7 | Disponibilidad del equipo | Muestra agentes del inbox / si hay alguien en línea | `config/routes.rb:597` | MVP | Sin exponer datos personales de agentes más allá de nombre/avatar. |
| W8 | Etiquetas desde el SDK | La web añade/quita etiquetas a la conversación | `config/routes.rb:598` | Después | — |
| W9 | Eventos personalizados | La web envía eventos (p. ej. para campañas/reglas) | `config/routes.rb:579` | Después | Con campañas. |
| W10 | Transcripción por email | El visitante pide copia por email | `config/routes.rb:587` | Después | — |
| W11 | Continuidad por email | Si el visitante se va, la conversación sigue por email | `app/models/channel/web_widget.rb:7` | Después | Requiere email entrante. |
| W12 | Videollamada desde el widget | Unirse a reunión de vídeo | `config/routes.rb:599-605` | **Nunca** | Fuera del foco; se puede compartir un enlace externo. |

### 2.7 integrations

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| Ig1 | Credenciales cifradas y reautorización | Cifra tokens/contraseñas si hay clave configurada; marca canales que requieren reautorizar tras N errores | `app/models/channel/email.rb:40-48`, `app/models/channel/telegram.rb:20-21`, `app/models/channel/whatsapp.rb:27,31` | MVP | F3. Cifrado **obligatorio** (no condicional), salud y caducidad por conexión (02 §6). |
| Ig2 | Slack | Conversaciones espejadas en un canal de Slack (bidireccional o solo alertas) | `config/integration/apps.yml:74-90`, `config/routes.rb:475-479` | Después | Backlog. |
| Ig3 | Dialogflow | Bot de Dialogflow por inbox | `config/integration/apps.yml:91-175` | **Nunca** | Bots externos vía API/webhooks (F5) e IA propia (F6). |
| Ig4 | Google Translate | Traducción de mensajes con credenciales propias | `config/integration/apps.yml:176-213` | Después | F6, proveedor abstraído. |
| Ig5 | OpenAI con clave propia | Funciones de IA con la clave del cliente | `config/integration/apps.yml:26-51` | Después | F6 (ADR-0015). |
| Ig6 | Videollamadas (Cloudflare/Dyte) | Crear reunión desde la conversación | `config/integration/apps.yml:214-254`, `config/routes.rb:480-485` | **Nunca** | Igual que W12. |
| Ig7 | Shopify | Pedidos del cliente en el panel lateral | `config/integration/apps.yml:256-262`, `config/routes.rb:486-494` | Después | Backlog. |
| Ig8 | Linear | Crear/vincular incidencias desde la conversación | `config/routes.rb:495-506` | Después | Backlog. |
| Ig9 | Notion | Conexión OAuth (fuente de contenido) | `config/routes.rb:451-453,507-511` | Después | F6 como fuente de conocimiento. |
| Ig10 | CRM LeadSquared | Empuja actividad de conversaciones a ese CRM | `config/integration/apps.yml:264-338` | **Nunca** | Integración concreta; se cubre con webhooks salientes. |
| Ig11 | Stripe | Datos de cliente de Stripe en el panel | `config/routes.rb:465-468` | Después | Backlog. |
| Ig12 | Apps de panel (iframe) | Incrusta una web externa en la conversación con contexto | `config/routes.rb:199` | Después | F5; iframe sandbox y `postMessage` con origen validado. |
| Ig13 | Bots de agente | Bot externo por webhook asignado a un inbox; token y secreto propios | `config/routes.rb:158-162,359,361`, `config/features.yml:46-49` | Después | F5/F6. |

### 2.8 conversations

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| Cv1 | Bandeja con pestañas y conteos | Mías / sin asignar / todas, con contadores | `config/routes.rb:205` | MVP | F2. Lista virtualizada, filtros en la URL. |
| Cv2 | Estados de la conversación | Abierta, pendiente, pospuesta, resuelta | `app/models/conversation.rb:92`, `config/routes.rb:234` | MVP | Transiciones legales en dominio (DOMAIN_MODEL §6), no `toggle`. |
| Cv3 | Posponer con opciones de tiempo | Hasta próxima respuesta, horas, mañana, semana… | `app/models/conversation.rb:17`, `app/javascript/dashboard/helper/commandbar/actions.js:22,34-40` | MVP | F4, despertar con job programado idempotente. |
| Cv4 | Prioridad | Baja, media, alta, urgente | `app/models/conversation.rb:93`, `config/routes.rb:235` | MVP | F4, con `version`/`If-Match` (ADR-0022). |
| Cv5 | Filtros avanzados de conversaciones | Filtro por estado, inbox, equipo, etiquetas, atributos… | `config/routes.rb:208` | MVP | F2/F4. |
| Cv6 | Vistas guardadas (carpetas) | Filtros guardados por usuario como carpetas de la barra lateral | `app/models/custom_filter.rb:19-33`, `conversation.routes.js:143-166` | MVP | F4. Límite por usuario. |
| Cv7 | Menciones, sin atender, participando | Vistas predefinidas | `conversation.routes.js:168-235`, `app/models/conversation.rb:101` | MVP | F2/F4. |
| Cv8 | Vista por inbox, etiqueta y equipo | Navegación lateral por cada uno | `conversation.routes.js:70-141` | MVP | F2/F4. |
| Cv9 | Ordenación | Por última actividad/último mensaje, creación, prioridad, no leídos | `app/models/conversation.rb:98-100`, `config/features.yml:332-335` | MVP | Orden estable con desempate por id. |
| Cv10 | Etiquetas en la conversación | Añadir/quitar etiquetas (catálogo de cuenta) | `config/routes.rb:221,396` | MVP | F4. Operaciones idempotentes (02 §2E). |
| Cv11 | Atributos personalizados de conversación | Asignar y borrar atributos | `config/routes.rb:239-240`, `app/models/custom_attribute_definition.rb:48` | MVP | F4. |
| Cv12 | Participantes | Agentes que siguen la conversación | `config/routes.rb:222`, `app/models/conversation.rb:136` | MVP | Pueden leer y escribir notas (ADR-0030). |
| Cv13 | Menciones a agentes | Mencionar en nota privada y notificar | `app/models/conversation.rb:133`, `app/models/notification.rb:42` | MVP | F4. |
| Cv14 | Leído / no leído | Última vista del agente, marcar como no leída, contadores de no leídos | `config/routes.rb:207,237-238` | MVP | F2. |
| Cv15 | Indicador de escritura | Agente/cliente escribiendo | `config/routes.rb:236` | MVP | Presencia en Valkey con TTL (02 §3). |
| Cv16 | Acciones masivas | Asignar, etiquetar, cambiar estado a varias | `config/routes.rb:76` | MVP | F4. Cada conversación en su transacción; resultado parcial visible. |
| Cv17 | Crear conversación saliente | Nueva conversación desde la UI hacia un contacto | `config/routes.rb:203` | MVP | Respeta ADR-0029 (no duplica la activa). |
| Cv18 | Resolución automática por inactividad | Resuelve tras N minutos sin actividad, con mensaje y etiqueta opcionales | `app/models/account.rb:6,57-59`, `app/models/conversation.rb:102-111`, `conversationWorkflow/index.vue:18-23` | MVP | F4, job programado por tenant. |
| Cv19 | Atajos de teclado y paleta de comandos | Resolver, reabrir, posponer, silenciar, enviar transcripción desde la paleta | `app/javascript/dashboard/helper/commandbar/actions.js:24-40` | MVP | F2 (roadmap). Diseño propio según `docs/design/UX_PRINCIPLES.md`. |
| Cv20 | Búsqueda global | Conversaciones, mensajes, contactos, artículos | `config/routes.rb:247-254` | MVP | F4, FTS PostgreSQL por tenant (02 §6). |
| Cv21 | "Tomar" conversación — (omni) | No existe como acción atómica: asignar a uno mismo sobrescribe sin condición | `app/controllers/api/v1/accounts/conversations/assignments_controller.rb:15-23` | MVP | F2, `UPDATE … WHERE assignee_id IS NULL`, 409 con quién la tomó (ADR-0030). |
| Cv22 | Atributos obligatorios al resolver **(premium)** | Exige rellenar atributos antes de resolver | `config/features.yml:245-248`, `conversationWorkflow/index.vue:28-33` | Después | — |
| Cv23 | Silenciar conversación | Deja de notificar mensajes nuevos de esa conversación | `config/routes.rb:231-232` | Después | — |
| Cv24 | Enviar transcripción por email | Al contacto o a una dirección | `config/routes.rb:233` | Después | Riesgo de exfiltración: limitar destinatarios. |
| Cv25 | Borradores en servidor | Borrador por conversación sincronizado | `config/routes.rb:224` | Después | En MVP borrador local en el navegador. |
| Cv26 | Galería de adjuntos de la conversación | Lista de ficheros | `config/routes.rb:241` | Después | — |
| Cv27 | Solicitar datos al contacto | Pide datos de contacto dentro del chat | `config/routes.rb:219` | Después | — |
| Cv28 | Borrar conversación | Solo administradores | `app/policies/conversation_policy.rb:6-8` | Después | F5 con política de retención y auditoría. |
| Cv29 | Monitores de conversación **(enterprise)** | Vigilancia con series temporales y reevaluación | `config/routes.rb:59-72`, `config/features.yml:288-292` | Después | Backlog. |
| Cv30 | Búsqueda avanzada con motor externo **(premium)** | Indexación de mensajes en un motor de búsqueda aparte | `app/models/message.rb:42`, `config/features.yml:209-221` | **Nunca** | PG FTS; motor externo solo si se mide la necesidad (02 §6, ADR-0026). |

### 2.9 messaging

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| M1 | Responder al cliente | Mensaje saliente por el canal del inbox | `config/routes.rb:212` | MVP | F2, `client_message_id` idempotente (02 §1 capa 3). |
| M2 | Nota privada | Mensaje interno no enviado al cliente | `app/models/message.rb:12` | MVP | F2. |
| M3 | Adjuntos | Hasta 15 adjuntos por mensaje | `app/models/message.rb:46` | MVP | F2, S3 genérico (ADR-0032). |
| M4 | Subida directa | Subida al almacenamiento antes de enviar | `config/routes.rb:223,538` | MVP | URL prefirmada, validación de tipo/tamaño. |
| M5 | Responder a un mensaje concreto | Cita/contexto de un mensaje anterior | `app/models/message.rb:108,114-117`, `app/services/whatsapp/incoming_message_service_helpers.rb:83-91` | MVP | Según matriz de capacidades del canal. |
| M6 | Estados de entrega | Enviado, entregado, leído, fallido con error externo | `app/models/message.rb:105,111`, `app/services/whatsapp/incoming_message_base_service.rb:51-68` | MVP | Estados monótonos + `unknown` sin reenvío a ciegas (02 §1 capa 4, §2D). |
| M7 | Reintentar envío fallido | Reenvío manual de un mensaje fallido | `config/routes.rb:216` | MVP | Decisión del agente, misma clave idempotente. |
| M8 | Mensajes de actividad | Eventos del sistema en el timeline (asignación, estado…) | `app/models/message.rb:89` | MVP | También cubre "cambios auditables en el timeline" (ADR-0030). |
| M9 | Respuestas predefinidas | Atajos de texto por cuenta | `config/routes.rb:178` | MVP | F4. |
| M10 | Variables en mensajes | Sustitución de variables de contacto/agente en textos | `app/models/message.rb:45` | MVP | Motor de plantillas sin ejecución de código. |
| M11 | Envío de plantilla de WhatsApp | Mensaje con parámetros de plantilla validados | `app/models/message.rb:49-65,78` | MVP | F3, ventana de 24 h (ADR-0028). |
| M12 | Ubicación, tarjetas de contacto y no soportados | Muestra ubicación/vCard; guarda marcador si el proveedor no puede mostrar el mensaje | `app/services/whatsapp/incoming_message_base_service.rb:84-98,151-162` | MVP | Tipos tipados por canal (DOMAIN_MODEL §7). |
| M13 | Email: citar el hilo anterior | Opción de añadir el hilo previo en la respuesta | `app/models/message.rb:113` | MVP | Con el canal email. |
| M14 | Protección contra inundación | Limita mensajes en ráfaga por conversación | `app/models/message.rb:68` | MVP | Rate limit por tenant/conexión (02 §6). |
| M15 | Ecos de mensajes propios | Un webhook con un mensaje que enviamos no crea otro mensaje | `app/services/whatsapp/incoming_message_base_service.rb:169-171` | MVP | Índice único por id de proveedor (02 §1 capa 5). |
| M16 | Grabar nota de voz | Grabador de audio en el editor | `config/features.yml:82-84` | Después | — |
| M17 | Editar/borrar mensaje | Marca de borrado y edición | `config/routes.rb:212`, `app/models/message.rb:109` | Después | Depende del canal; nunca borrar del proveedor sin soporte. |
| M18 | Contenido interactivo | Botones, selección, tarjetas, formularios, artículos, CSAT en línea | `app/models/message.rb:90-104` | Después | Junto a bots (F5/F6). |
| M19 | Traducir mensaje | Traducción bajo demanda | `config/routes.rb:213-217` | Después | F6. |

#### 2.9.1 Campañas (sin módulo propio; propuesta: `messaging` + `automation`)

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| Cp1 | Campañas continuas en el widget | Mensaje proactivo según URL/tiempo en página, opcionalmente solo en horario | `app/models/campaign.rb:7,17-18,50`, `config/routes.rb:578` | Después | Backlog. |
| Cp2 | Campañas puntuales (SMS/WhatsApp) | Envío programado a una audiencia (p. ej. por etiquetas) | `app/models/campaign.rb:5,12,15,61-67` | Después | F5; plantillas de marketing con coste (ADR-0028), opt-in y límites. |
| Cp3 | Analítica de campañas **(enterprise)** | Métricas y contactos por campaña | `config/routes.rb:194-197`, `config/features.yml:293-297` | Después | — |

### 2.10 assignments

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| A1 | Asignar a un agente | Asignación manual (también a uno mismo) | `config/routes.rb:220`, `assignments_controller.rb:15-23` | MVP | F2, con `version` y aviso de colisión (ADR-0022, 0030). |
| A2 | Asignar a un equipo | Cambia el equipo de la conversación | `assignments_controller.rb:36-43` | MVP | F4. |
| A3 | Auto-asignación round-robin por inbox | Elige siguiente agente en línea con capacidad de una cola | `app/services/auto_assignment/inbox_round_robin_service.rb:1-63` | MVP | F4, estado en PostgreSQL con `FOR UPDATE SKIP LOCKED` (02 §4). |
| A4 | Políticas de asignación | Orden, prioridad de la cola (más antigua / más tiempo esperando), reparto justo por ventana, excluir conversaciones antiguas | `app/models/assignment_policy.rb:1-38`, `config/routes.rb:420-427` | MVP | F4: cola FIFO/por prioridad, drenado al conectarse, explicación de decisiones (02 §4). |
| A5 | Capacidad por agente **(premium)** | Límite de conversaciones abiertas por agente y por inbox | `config/routes.rb:187-192`, `config/features.yml:249-252`, `app/models/account_user.rb:15` | MVP | F4, en el núcleo (no premium). |
| A6 | Agentes asignables | Lista de agentes elegibles para una conversación/inbox | `config/routes.rb:168,357` | MVP | F2. |
| A7 | Reasignar si el asignado pierde acceso | Reasigna si el agente ya no es miembro del inbox | `app/models/concerns/auto_assignment_handler.rb:58-67` | MVP | F4, como evento explícito, no callback. |
| A8 | Asignar a un bot | Conversación asignada a un bot de agente | `assignments_controller.rb:45-47` | Después | Con bots (F5/F6). |

### 2.11 automation

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| Au1 | Reglas por evento | Conversación creada/actualizada/abierta/resuelta y mensaje creado | `app/listeners/automation_rule_listener.rb:2-35` | MVP | F4, disparo desde outbox (02 §5). |
| Au2 | Condiciones | Contenido, email, país, estado, tipo de mensaje, idioma, asignado, equipo, referer, ciudad, empresa, inbox, asunto, teléfono, prioridad, idioma de conversación, etiquetas, nota privada y atributos personalizados; Y/O | `app/models/automation_rule.rb:55-58,83-90,142-155` | MVP | AST tipado validado por esquema (02 §5). |
| Au3 | Acciones | Enviar mensaje/adjunto/email a equipo/transcripción, etiquetar, asignar/desasignar agente o equipo, webhook, silenciar, cambiar estado/prioridad, posponer, nota privada | `app/models/automation_rule.rb:60-65` | MVP | Lista blanca con antibucles, idempotencia, dry-run y log visible (02 §5). Webhook de acción: con F5. |
| Au4 | Clonar regla | Duplicar una regla | `config/routes.rb:179-181` | MVP | Trivial con versionado. |
| Au5 | Macros | Secuencia de acciones ejecutable a mano; personales o globales | `app/models/macro.rb:19-46`, `config/routes.rb:182-184` | MVP | F4. Mismas acciones tipadas que automation. |
| Au6 | SLA **(enterprise)** | Políticas de primera respuesta, siguiente respuesta y resolución; incumplimientos notificados | `config/routes.rb:185,329-334`, `config/features.yml:130-134`, `app/models/notification.rb:44-46` | MVP | F4 "SLA básico" (primera respuesta, resolución) con jobs programados. |
| Au7 | Ejecución diferida | La regla espera de 10 min a 30 días y revalida antes de actuar | `app/models/automation_rule.rb:28-31,157-186`, `app/listeners/automation_rule_listener.rb:69-80` | Después | Backlog; el diseño de omni (eventos de tiempo "sin respuesta en X min") lo permite. |
| Au8 | Condiciones evaluadas por IA | "Detecta / no detecta" una descripción en lenguaje natural | `app/models/automation_rule.rb:92-131` | Después | F6, con evaluación previa (ADR-0015). |

### 2.12 notifications

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| N1 | Centro de notificaciones | Lista, leer todo, marcar no leída, posponer, borrar | `config/routes.rb:398-408` | MVP | F4. |
| N2 | Tipos de notificación | Conversación creada, asignada, mensaje nuevo en asignada o en la que participo, mención, SLA incumplido | `app/models/notification.rb:38-48` | MVP | F4. Llamada perdida: con voz. |
| N3 | Preferencias por tipo y medio | Email y push por tipo; por defecto solo asignación | `config/routes.rb:409`, `app/models/account_user.rb:51-56` | MVP | F4. |
| N4 | Push web | Suscripción del navegador | `config/routes.rb:573` | MVP | F4 (roadmap). Móvil: N6. |
| N5 | Vista de bandeja de notificaciones | Pantalla tipo bandeja basada en notificaciones | `config/features.yml:126-129`, `dashboard.routes.js:7,33` | Después | — |
| N6 | App móvil | Apps nativas con enlaces profundos | `config/routes.rb:805-806` | Después | Backlog; la SPA debe ser usable en móvil. |

### 2.13 webhooks (y API pública)

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| Wh1 | Webhooks salientes | Por cuenta o inbox, suscripción a eventos (conversación, contacto, mensaje, escritura, inbox, artículos), con secreto | `app/models/webhook.rb:1-57`, `config/routes.rb:463` | Después | F5: firmados, reintentos con backoff, registro de entregas. |
| Wh2 | API REST de cuenta documentada | API con token y documentación Swagger | `config/routes.rb:48-540,877-878` | Después | F5. omni ya es contract-first (ADR-0017); exponer es decisión de producto. |
| Wh3 | API pública de cliente | Crear contacto/conversación/mensajes desde una app propia del cliente | `config/routes.rb:705-727` | Después | F5. |
| Wh4 | Diagnóstico de webhooks entrantes y replay — (omni) | No existe | — | MVP | F3 (roadmap): `webhook_receipts` con estado, reprocesar, DLQ (02 §6). |

### 2.14 billing

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| B1 | Planes, suscripción y límites **(enterprise)** | Resumen de facturación, checkout, moneda, límites | `config/routes.rb:651-669`, `settings/settings.routes.js:14,59` | Después | F5, tras flag; desactivable en self-hosted (ADR-0026). |
| B2 | Recargas/créditos **(enterprise)** | Compra de créditos (p. ej. IA) | `config/routes.rb:664-665` | Después | F5/F6. |

### 2.15 audit

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| Ad1 | Registro de auditoría **(enterprise)** | Cambios de configuración (reglas, webhooks…) visibles al admin | `config/routes.rb:169`, `config/features.yml:111-114`, `app/models/webhook.rb:59`, `app/models/automation_rule.rb:199` | Después | F5 completo. En MVP: actividad en el timeline (M8) y log de automatizaciones. |
| Ad2 | IP en auditoría **(enterprise)** | Guarda IP de la acción | `config/features.yml:278-283` | Después | F5. |

### 2.16 analytics

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| An1 | Informe general | Volumen, primera respuesta, resolución, mensajes enviados | `config/routes.rb:621-638` | MVP | F4, read models desde eventos. |
| An2 | Informes por agente, equipo e inbox | Resúmenes por dimensión | `config/routes.rb:612-619` | MVP | F4. |
| An3 | Métricas en vivo | Conversaciones abiertas/sin asignar ahora, agrupadas | `config/routes.rb:640-645` | MVP | F4, base de los SLOs del piloto. |
| An4 | Por etiqueta, por canal y matriz inbox×etiqueta | Más dimensiones | `config/routes.rb:617-618,634` | Después | — |
| An5 | Distribución de primera respuesta y tráfico por hora | Histogramas/mapa de calor | `config/routes.rb:631,635` | Después | — |
| An6 | CSAT | Encuesta tras resolver, plantilla por inbox, respuestas, métricas, descarga | `config/routes.rb:320-328,385-387,724`, `app/models/inbox.rb:12-13` | Después | Ver pregunta 2. |
| An7 | Informe de SLA **(enterprise)** | Cumplimiento por política | `config/routes.rb:329-334` | Después | El SLA básico (Au6) va en MVP; el informe dedicado después. |
| An8 | Métricas de bots | Resolución por bot | `config/routes.rb:624,633` | Después | Con bots/IA. |
| An9 | Exportar informes | Descarga CSV | `config/routes.rb:323,332` | Después | — |
| An10 | Resumen anual | Resumen "año en revisión" | `config/routes.rb:639` | **Nunca** | Sin valor operativo. |

### 2.17 ai

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| AI1 | Asistentes que responden **(enterprise)** | Asistentes por inbox con escenarios, playground y métricas | `config/routes.rb:85-108` | Después | F6, humano en el bucle; envío autónomo con opt-in (ADR-0015). |
| AI2 | Copiloto del agente **(enterprise)** | Hilos de chat con aprobación/rechazo de acciones | `config/routes.rb:119-126` | Después | F6. |
| AI3 | Tareas de IA | Reescribir, resumir, sugerir respuesta, seguimiento | `config/routes.rb:148-153`, `config/features.yml:242-244` | Después | F6, primeras candidatas (sugerencias y resúmenes). |
| AI4 | Conocimiento: documentos y FAQ sugeridas **(enterprise)** | Documentos sincronizados y FAQ propuestas para aprobar | `config/routes.rb:113-116,144-147` | Después | F6, pgvector (ADR-0012). |
| AI5 | Herramientas personalizadas y servidores MCP **(enterprise)** | El asistente llama a herramientas externas | `config/routes.rb:127-143` | Después | F6+, allowlist y auditoría. |
| AI6 | Transcripción de audio | Transcribe notas de voz | `app/models/account.rb:59` | Después | F6. |
| AI7 | Traducción automática **(enterprise)** | Traduce la conversación automáticamente | `config/routes.rb:213`, `config/features.yml:312-316` | Después | F6. |

### 2.18 Centro de ayuda (sin módulo propio; propuesta: módulo nuevo `knowledge` o dentro de `ai`)

| # | Función | Qué hace en Chatwoot | Ref | Prioridad | Nota para omni |
|---|---|---|---|---|---|
| H1 | Portales | Varios portales por cuenta, multidioma, logo, dominio propio con SSL, archivar | `config/routes.rb:513-520`, `config/features.yml:42-45` | Después | Backlog / F6 como base de conocimiento. |
| H2 | Categorías y artículos | Editor, orden, acciones masivas (estado, categoría, traducción, borrado), vista previa | `config/routes.rb:521-535` | Después | — |
| H3 | Portal público | Páginas públicas por idioma, búsqueda, sitemap, artículo en markdown, píxel de lectura | `config/routes.rb:729-740` | Después | — |
| H4 | Generación del centro de ayuda con IA | En el onboarding | `config/routes.rb:77-79` | Después | F6. |

---

## 3. Fallos o puntos débiles observados que afectan al MVP

| # | Observación (comportamiento) | Ref | Función MVP afectada | Cómo lo evita omni |
|---|---|---|---|---|
| F1 | La deduplicación de mensajes entrantes de WhatsApp combina una búsqueda previa por id del proveedor y un lock atómico en Redis; el id del proveedor en mensajes tiene índice **no único**. Si el lock caduca o Redis se reinicia, nada en la BD impide el duplicado. | `app/services/whatsapp/incoming_message_base_service.rb:34-39`, `app/services/whatsapp/incoming_message_service_helpers.rb:105-109`, `app/models/message.rb:38` | Ch2, M15 | `webhook_receipts` y índice único por id de proveedor ([02 §1](../plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#1-mensajes-duplicados-y-múltiples-entradas)). |
| F2 | La búsqueda del mensaje por id del proveedor (para estados y dedup) no se acota por inbox ni por cuenta. | `app/services/whatsapp/incoming_message_service_helpers.rb:99-103` | M6 | Toda búsqueda por id externo incluye `channel_connection_id` y tenant (RLS). |
| F3 | Find-or-create de conversación en la aplicación ("última no resuelta" o "última" con bloqueo), sin restricción en BD: dos webhooks simultáneos pueden crear dos conversaciones. Con la opción de una sola conversación se reutiliza incluso una resuelta antigua. | `app/services/whatsapp/incoming_message_base_service.rb:108-129` | In5, Cv2 | Índice único parcial + `ON CONFLICT` + reapertura con ventana (ADR-0029, [02 §2](../plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#2-race-conditions-al-crearactualizar-conversaciones)). |
| F4 | El orden de mensajes se apoya en `created_at`/id (índices por fecha), no en una secuencia por conversación. | `app/models/message.rb:27-37,124` | M1, M8 | `seq` por conversación (ADR-0021, 02 §2C). |
| F5 | Round-robin con una lista en Redis que se reconstruye cuando no coincide con los miembros del inbox; el estado puede desincronizarse y no hay capacidad en el algoritmo base. | `app/services/auto_assignment/inbox_round_robin_service.rb:19-63` | A3, A5 | Carga y elegibilidad en PostgreSQL con `FOR UPDATE SKIP LOCKED` y reconciliación ([02 §4](../plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#4-enrutamiento-y-asignación-automática)). |
| F6 | La auto-asignación corre en callbacks del modelo (antes y después de guardar la conversación), mezclando persistencia y efectos. | `app/models/concerns/auto_assignment_handler.rb:5-41` | A3, A7 | Job idempotente encolado con `InsertTx` en la misma transacción (ADR-0016). |
| F7 | Asignar (incluido a uno mismo) sobrescribe sin condición; no hay "Tomar" protegido ni comprobación de versión. Cualquier agente con acceso al inbox o al equipo ve y responde. | `app/controllers/api/v1/accounts/conversations/assignments_controller.rb:15-23`, `app/policies/conversation_policy.rb:10-36` | A1, Cv21 | "Tomar" condicional, 409, aviso de colisión y `assignee_only` opcional (ADR-0030, [02 §3](../plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#3-lock-de-conversación-y-colisión-de-agentes)). |
| F8 | El antibucle de automatizaciones ignora eventos de conversación causados por una automatización, pero los eventos de mensaje creado siguen otra ruta de filtrado; no hay profundidad máxima ni registro de ejecución por evento visible en el código leído. | `app/listeners/automation_rule_listener.rb:18-56` | Au1–Au3 | `causation_id`, profundidad, `automation_executions` única por regla+evento y log visible ([02 §5](../plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#5-reglas-automáticas-automation)). |
| F9 | El webhook de Telegram lleva el token del bot en la ruta y el controlador encola el payload sin verificar cabecera secreta ni deduplicar; WhatsApp resuelve el inbox por número de teléfono en la URL. | `config/routes.rb:756,758-759`, `app/controllers/webhooks/telegram_controller.rb:1-10` | Ch2, Ch9 | Token opaco por conexión en la URL, verificación de firma/`secret_token`, `webhook_receipts` (02 §1 capa 1). |
| F10 | Cifrado de credenciales condicionado a que exista configuración de cifrado. | `app/models/channel/email.rb:44-48`, `app/models/channel/telegram.rb:20-21` | Ig1 | Cifrado obligatorio; `omni config check` falla sin clave (ADR-0026). |
| F11 | Un aviso de error de WhatsApp registra en logs el número del contacto. | `app/services/whatsapp/incoming_message_service_helpers.rb:79-81` | Ch2 | Regla de omni: sin PII ni payloads en logs. |
| F12 | Estados de entrega sin estado "desconocido": no se distingue un timeout del proveedor de un fallo. | `app/models/message.rb:105` | M6, M7 | Estado `unknown` + reconciliación, sin reenvío automático (02 §1 capa 4). |

---

## 4. Lista del MVP agrupada (vista para la spec 0000), en orden de dependencias

1. **Plataforma e identidad (F1)**: I1, I5, I6 · T1, T2, T3, T4 (+ rol supervisor), T9 · aislamiento de tenant.
2. **Contactos (F2)**: C1, C2, C3 (identidades por canal), C4, C7, C8.
3. **Inboxes y simulador (F2)**: In1, In2, In6, In7 · Ch1.
4. **Ingestión fiable (F2)**: Wh4 (base: `webhook_receipts`), M15, M14.
5. **Conversaciones (F2)**: Cv2, In5 (una activa, ADR-0029), Cv17, Cv14, Cv15.
6. **Mensajería (F2)**: M1, M2, M3, M4, M6, M7, M8, M12.
7. **Asignación manual y "Tomar" (F2)**: A1, A6, Cv21, Cv12.
8. **UI núcleo (F2)**: Cv1, Cv5, Cv7, Cv8, Cv9, Cv19, T8.
9. **Canales reales (F3)**: Ig1, In8, In9 · Ch2, Ch3, Ch4, M11, M5 (WhatsApp) → Ch9 (Telegram) → Ch10 + W1–W7 (widget) → Ch11, M13 (email).
10. **Organización (F4)**: Tm1, Tm3, Tm4, Tm5 · Cv10, C5, Cv11, C6, Cv4, Cv3, Cv6, Cv13 · C9, C10.
11. **Asignación automática (F4)**: A2, A3, A4, A5, A7, Tm2.
12. **Productividad (F4)**: M9, M10, Au5, Cv16.
13. **Automatización y SLA (F4)**: Au1, Au2, Au3, Au4, In3, In4, Cv18, Au6.
14. **Notificaciones (F4)**: N1, N2, N3, N4.
15. **Búsqueda y reportes (F4)**: Cv20, An1, An2, An3.
16. **Seguridad de acceso (F4)**: I2 (OIDC), I3, I4.

## 5. Hechos verificados vs Suposiciones

**Hechos verificados (con `ruta:línea @v4.20.3`):** todo lo que figura en las tablas con referencia a archivos fuera de `enterprise/`: existencia de rutas/endpoints, modelos de canal, flags y su valor por defecto, listas de condiciones/acciones de automatización y macros, tipos de notificación, eventos de webhook, estados de conversación y de mensaje, y los puntos débiles de §3 (leídos en el código).

**Suposiciones (no verificadas en código):**
- Comportamiento detallado de las funciones **(enterprise)** (SLA, roles personalizados, auditoría, capacidad avanzada, Captain/copiloto, monitores, billing, llamadas, traducción automática, SAML): deducido solo del nombre de la ruta en `config/routes.rb`, del flag en `config/features.yml` y del nombre visible en las rutas del dashboard. No se leyó `enterprise/`.
- Widget: el comportamiento del SDK (W5, W8, W9) se infiere de las rutas `api/v1/widget` y del modelo del canal; no se leyó `app/javascript/widget/`.
- Pantalla `settings/templates`: se interpreta como gestión de plantillas de mensajes de proveedor (WhatsApp/Twilio) por inbox, a partir de sus imports y claves de búsqueda.
- "Silenciar" (Cv23) se interpreta como dejar de recibir avisos de esa conversación; no se leyó su implementación.
- F8: no se leyó el método que filtra eventos de mensaje creado ni el servicio de acciones; la ausencia de profundidad máxima y de log por ejecución es una inferencia del código leído.
- Estados de entrega (F12): no se leyó el servicio de actualización de estados; la monotonía de transiciones no está verificada.
- Las fases asignadas en "Nota para omni" siguen el roadmap; para funciones que el roadmap no nombra (p. ej. Telegram en MVP), se aplica la decisión de Diego de ADR-0028.

## 6. Preguntas abiertas para Diego

1. **Email con OAuth (Microsoft 365 / Google) en el MVP.** Microsoft 365 ya no acepta contraseñas básicas por IMAP/SMTP en la mayoría de tenants, así que un piloto en Outlook no podría conectar solo con IMAP/SMTP. *Recomendación:* MVP con IMAP/SMTP genérico y, si el piloto usa Microsoft 365, adelantar OAuth de Microsoft a F3/F4 (verificar en la documentación oficial de Microsoft al escribir la spec del canal).
2. **CSAT (An6).** No está en F4 del roadmap. *Recomendación:* Después; si el piloto lo exige, versión mínima (1 pregunta tras resolver, widget + email) al final de F4.
3. **Importación de contactos (C12).** *Recomendación:* Después; en F4 solo un import CSV sencillo si el piloto migra desde otro sistema.
4. **Campañas (Cp1–Cp2).** *Recomendación:* Después (F5). Las masivas de WhatsApp tienen coste por plantilla de marketing y riesgo de calidad del número.
5. **Canal API genérico (Ch14) y API pública (Wh2–Wh3).** *Recomendación:* Después (F5) juntos, con webhooks salientes firmados (Wh1).
6. **Voz (Ch8, Ch23, C20): ¿Después en backlog o Nunca?** *Recomendación:* Después sin fase; no condiciona la arquitectura (ADR-0007).
7. **Centro de ayuda (H1–H4).** *Recomendación:* Después, ligado a F6 como base de conocimiento; ¿se necesita además un portal público para clientes?
8. **Fusión de contactos en el MVP (C9).** Con WhatsApp + email una persona aparece como dos contactos. *Recomendación:* MVP con fusión manual auditada; deshacer fusión y detección de duplicados, Después.
