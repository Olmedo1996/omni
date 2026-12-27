# 0059 · Campañas segmentadas con consentimiento

**Estado:** Approved · **Módulo dueño:** campaigns (nuevo), con contacts y conversations · **Fecha:** 2026-12-27

## 1. Problema
Una empresa quiere avisar a muchos clientes a la vez: una promoción, un recordatorio de pago o un cambio de horario. Hoy en omni solo se puede escribir conversación por conversación. Chatwoot tiene campañas puntuales por WhatsApp y SMS, pero sin registro de a quién se envió, sin consentimiento ni baja, sin pausa, y con envíos duplicados conocidos (issue #12821). Ver [docs/research/campaigns-chatwoot-libredesk.md](../../docs/research/campaigns-chatwoot-libredesk.md).

## 2. Objetivos / No objetivos
**Objetivos**
- Enviar una plantilla aprobada de WhatsApp (PR 1) o un correo (PR 2) a los contactos que cumplen un filtro de contactos (spec 0038) o una vista guardada de contactos.
- Respetar el consentimiento de marketing de cada contacto, con historial, y dar de baja a quien escribe una palabra de baja o usa el enlace de baja del correo.
- Saber qué pasó con cada destinatario: enviado, entregado, leído, respondido, fallido u omitido con el motivo.
- Programar, pausar, reanudar y cancelar, con un ritmo de mensajes por minuto.
- Nunca enviar dos veces la misma campaña al mismo contacto.

**No objetivos (por ahora)**
- Campañas continuas del widget (mensaje según la URL): otra spec.
- SMS: omni no tiene canal de SMS.
- Pruebas A/B, envíos recurrentes o goteo por etapas.
- Editor visual de correos: el correo es Markdown, como las respuestas (spec 0039).

## 3. Actores, tenant y permisos
- Permiso nuevo `campaigns.manage` (crear, editar, programar, pausar, cancelar), que tienen admin y los roles propios que lo incluyan (spec 0056). `campaigns.read` para ver campañas e informes; lo tiene también el supervisor.
- El consentimiento de un contacto lo cambia quien tiene `contacts.write`; queda en su historial.
- Todo vive en el tenant de la sesión; la bandeja de la campaña tiene que ser de la empresa y visible para quien la crea.

## 4. Flujos
### Principal (WhatsApp)
1. Campañas → Nueva campaña: nombre, bandeja de WhatsApp, plantilla aprobada y sus variables (texto fijo o un dato del contacto: nombre, nombre de pila, correo, teléfono o un atributo propio).
2. Audiencia: un filtro de contactos o una vista guardada de contactos. Se ve el número estimado de destinatarios y cuántos quedarán fuera por consentimiento o por no tener teléfono.
3. Consentimiento: «Solo a quienes aceptaron» (por defecto) o «A todos menos a quienes se dieron de baja».
4. Ritmo (por defecto 60 por minuto, de 1 a 600) y fecha: ahora o programada.
5. Al arrancar se congela la audiencia: se crea una fila por destinatario. Un contacto que cumple el filtro después no entra.
6. El envío va por lotes al ritmo elegido. Cada destinatario abre (o reutiliza) su conversación en la bandeja y recibe la plantilla como un mensaje del sistema «Campaña: …», así la respuesta del cliente cae en la conversación normal.
7. El informe muestra cuántos se enviaron, entregaron, leyeron, respondieron, fallaron y se omitieron, y la lista de destinatarios con su estado y un enlace a la conversación.

### Alternativos y de fallo
- Pausar deja de tomar destinatarios; los que ya salieron siguen su curso. Reanudar sigue desde donde quedó.
- Cancelar marca los pendientes como omitidos («Cancelada») y no se puede deshacer.
- Si la plantilla deja de estar aprobada o la bandeja se desconecta, la campaña se pausa sola con el motivo y avisa a quien la creó.
- Un destinatario bloqueado, borrado, sin teléfono o sin consentimiento al momento de enviar se omite con su motivo.
- Un error del proveedor para un destinatario lo marca fallido con el motivo (sin el contenido), sin detener la campaña. Diez fallos seguidos pausan la campaña.

### Baja
- Palabras de baja configurables por empresa (por defecto BAJA, STOP, CANCELAR, UNSUBSCRIBE), comparadas sin mayúsculas ni tildes con el mensaje completo del cliente. Quien las escribe queda dado de baja y recibe, si la empresa la configuró, una respuesta.
- Palabras de alta (por defecto ALTA, START) vuelven a aceptar.
- En el correo (PR 2): enlace de baja firmado al pie y cabeceras `List-Unsubscribe` y `List-Unsubscribe-Post` (baja en un clic).

## 5. Reglas de negocio e invariantes
1. Una campaña envía como máximo un mensaje por contacto: `UNIQUE (campaign_id, contact_id)`.
2. El consentimiento se lee dos veces: al congelar la audiencia y justo antes de enviar a cada uno.
3. Un contacto dado de baja nunca recibe una campaña, sea cual sea el modo.
4. Estados de la campaña: borrador → programada → en curso ⇄ pausada → terminada; cancelada desde cualquiera antes de terminar. Solo un borrador se edita.
5. Estados del destinatario: pendiente → enviando → enviado | fallido | omitido. Entregado, leído y respondido se derivan del mensaje y de la conversación, no se guardan dos veces.
6. «Respondió» = un mensaje del cliente en esa conversación después del envío, dentro de 7 días.
7. Las variables vacías no se envían: el destinatario se omite («Falta el dato X»), como hace Meta si llega una variable vacía.
8. El mensaje de campaña no reabre una conversación resuelta hace más de lo que la spec 0016 permite; abre una nueva.
9. Nada de la campaña (texto, variables, motivo) va a los logs; solo ids y conteos.

## 6. Concurrencia e idempotencia
- Arrancar es `UPDATE campaigns SET status='running' WHERE id=$1 AND status='scheduled' RETURNING`: dos programadores no arrancan dos veces.
- Cada lote toma destinatarios con `FOR UPDATE SKIP LOCKED`, los pasa a «enviando» en la misma transacción y encola el envío de cada uno con clave única (campaña, contacto).
- El envío usa la idempotencia de mensajes existente (spec 0012) con `client_message_id = campaign:<id>:<contact>`: un reintento no duplica el mensaje.
- Pausar o cancelar cambia el estado con la versión leída; un lote que corre lee el estado antes de tomar y no toma si no está «en curso».
- El ritmo se mide por minuto con `next_batch_at`; un solo job de avance por campaña (único por campaña).

## 7. Contratos
### API
- `GET/POST /api/v1/campaigns`, `GET/PATCH/DELETE /api/v1/campaigns/{id}` (solo borrador para PATCH y DELETE).
- `POST /api/v1/campaigns/{id}/schedule|pause|resume|cancel`, con `If-Match`.
- `POST /api/v1/campaigns/audience-preview` → `{total, sendable, skipped: {no_consent, no_phone, blocked}}`.
- `GET /api/v1/campaigns/{id}/report` y `GET /api/v1/campaigns/{id}/recipients?state=&cursor=`.
- `PUT /api/v1/contacts/{id}/consent` `{status: granted|revoked, note}` y `GET /api/v1/contacts/{id}/consent-events`.
- `GET/PUT /api/v1/tenant/marketing` (palabras de baja y alta y sus respuestas).
- Errores: 409 `campaign_not_editable`, 409 `version_conflict`, 422 `template_not_approved`, 422 `inbox_not_whatsapp`, 422 `invalid_filter`.
### Realtime
- `campaign.updated` para la empresa (estado y conteos), sin datos de contactos.
### Webhooks salientes
- `contact.consent_changed` (spec 0043).

## 8. Datos
- `contacts`: `marketing_consent` (`unknown`, `granted`, `revoked`) y `marketing_consent_at`.
- `contact_consent_events`: contacto, estado, fuente (`agent`, `keyword`, `email_link`, `import`, `api`), actor, nota corta, fecha.
- `campaigns`: nombre, bandeja, canal, plantilla (nombre e idioma) y variables, filtro o vista, modo de consentimiento, ritmo, estado, fechas, `next_batch_at`, motivo de pausa, autor, versión.
- `campaign_recipients`: campaña, contacto, estado, motivo, conversación, mensaje, `sent_at`; único (campaña, contacto).
- `tenant_marketing_settings`: palabras de baja y alta y sus respuestas.
- Todas con `tenant_id` y RLS. Las filas de destinatarios se borran con la campaña; una campaña terminada se conserva un año.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot v4.21 | omni | Por qué cambia |
|---|---|---|---|
| Audiencia | etiquetas | filtro de contactos 0038 o vista guardada | Reutiliza lo que ya existe y permite atributos |
| Destinatarios | no se guardan | una fila por contacto | Informe, reintentos y sin duplicados |
| Consentimiento | no existe | estado con historial y baja por palabra o enlace | Ley y reputación del número |
| Control | sin pausa | pausar, reanudar, cancelar, ritmo | Evita bloqueos de Meta y errores grandes |
| Duplicados | candado de Redis | clave única en PostgreSQL | El candado puede caducar |

## 9. UX
- Nueva sección «Campañas» en el riel (con el permiso). Lista con estado, bandeja, fecha y avance «120 de 300».
- Asistente en tres pasos (mensaje, audiencia, envío) con vista previa de la plantilla con los datos de un contacto de ejemplo.
- Informe: cinco números grandes (enviados, entregados, leídos, respondieron, fallidos) y la tabla de destinatarios filtrable por estado.
- Ficha del contacto: «Marketing: Aceptó / No dijo / Se dio de baja» con su historial y el botón para cambiarlo.
- Conversación: el mensaje de campaña se ve con la etiqueta «Campaña: nombre».
- Ajustes → Mensajería → Baja de marketing: palabras y respuestas.

## 10. Observabilidad y auditoría
- Métricas `omni.campaign_recipients` por resultado y `omni.campaign_batches`.
- Audit: crear, programar, pausar, reanudar, cancelar campaña; cambio de consentimiento por una persona.
- Logs solo con ids y conteos.

## 11. Tests
- Unitarios: estados, palabras de baja (tildes y mayúsculas), variables y su omisión.
- Integración con el Meta falso: audiencia congelada, ritmo, pausa y reanudación, cancelación, omitidos, informe con entregado y leído, respuesta del cliente, baja por palabra.
- Concurrencia: dos avances a la vez no envían dos veces; reintento del envío sin duplicar.
- Aislamiento: operaciones, jobs y tablas nuevas declaradas; otra empresa no ve campañas, destinatarios ni consentimientos.
- E2E: crear y enviar una campaña al Meta falso y ver el informe.

## 12. Criterios de aceptación
- [ ] Dada una audiencia de 3 contactos con consentimiento y 1 sin él, cuando envío en modo «Solo a quienes aceptaron», entonces salen 3 y 1 queda omitido «Sin consentimiento».
- [ ] Dado un contacto que escribe «Baja», cuando arranca otra campaña, entonces queda omitido aunque el modo sea «todos menos bajas».
- [ ] Dada una campaña en curso, cuando la pauso, entonces no sale ningún mensaje nuevo hasta reanudarla.
- [ ] Dado un reintento del job de envío, entonces el contacto recibe un solo mensaje.

## 13. Rollout
- PR 1: consentimiento, palabras de baja, campañas de WhatsApp, informe, panel y guía.
- PR 2: campañas de correo con enlace de baja y `List-Unsubscribe`.
- Sin flag: la sección solo aparece con el permiso, y un admin nuevo empieza sin campañas.

## 14. Clarificaciones
Recomendaciones aprobadas por la propia sesión bajo la regla de Diego del 2026-12-24 («Continúa automáticamente»):
1. La audiencia reutiliza el filtro de contactos y las vistas guardadas, sin un constructor nuevo.
2. Por defecto «Solo a quienes aceptaron»; la otra opción existe porque muchas empresas no registraron el consentimiento antes.
3. La audiencia se congela al arrancar.
4. Ritmo por defecto 60 por minuto: Meta limita por calidad del número y un envío lento reduce bloqueos.
5. El mensaje de campaña entra en la conversación normal del contacto, así la respuesta se atiende como cualquier otra.
6. Diez fallos seguidos pausan la campaña.
7. Correo en un segundo PR.

## 15. Preguntas abiertas
Ninguna.

### Notas de la implementación (parte 1)

- La audiencia es siempre el filtro de contactos (JSON). `audience_view_id` queda en la base pero no en la API: la vista solo sirve para copiar su filtro en el asistente.
- Sin realtime: la lista y el informe se leen de nuevo cada pocos segundos mientras la campaña está programada o enviando.
- Un *tick* global cada minuto despierta las campañas cuya hora o siguiente lote llegó; programar «ahora» y seguir encolan el avance al momento. El último destinatario termina la campaña sin esperar al siguiente lote.
- Un contacto con teléfono y sin identidad de WhatsApp recibe la plantilla en su número (se usa el teléfono sin el «+»).
- El webhook `contact.consent_changed` queda para más adelante.
- Variables desde atributos personalizados: el backend las acepta (`attr.<clave>`); el asistente ofrece por ahora nombre, primer nombre, correo, teléfono y texto fijo.

### Notas de la implementación (parte 2: correo)

- La campaña tiene `channel` (`whatsapp` o `email`). La de correo guarda asunto (hasta 255) y texto (hasta 20 000) y no lleva plantilla; la base lo garantiza con un CHECK por canal. La bandeja tiene que ser de correo.
- El asunto y el texto aceptan datos del contacto entre llaves (`{{first_name}}`, `{{name}}`, `{{email}}`, `{{phone}}`, `{{attr.<clave>}}`). Un dato que no existe se rechaza al guardar; a un contacto que no tiene el dato no se le envía (motivo «Les falta un dato»), como con las variables de WhatsApp.
- El texto es texto plano: los enlaces se pueden pulsar. El editor de correos con formato queda fuera (§2).
- Quien no tiene correo queda fuera con el motivo `no_email`. Un contacto importado con correo que nunca escribió al buzón recibe el correo en esa dirección.
- Baja: en lugar de un enlace firmado, cada destinatario tiene un token aleatorio de 64 caracteres (la empresa en 16 bytes y 32 bytes al azar, base64url), guardado tal cual y único por empresa. Guardarlo hace que un reintento del envío escriba el mismo enlace y permite dar de baja aunque la clave del servidor cambie. El token solo da de baja a ese contacto, no deja leer nada más.
- Cada correo lleva `List-Unsubscribe: <…/api/public/v1/unsubscribe/{token}>` y `List-Unsubscribe-Post: List-Unsubscribe=One-Click` (RFC 8058), y al pie una línea en el idioma del correo con el enlace a la página `/unsubscribe/{token}`.
- La ruta pública: `GET` solo dice si ya se dio de baja (un antivirus que abre los enlaces no da de baja a nadie); `POST` revoca el consentimiento con origen `email_link`, una sola vez aunque se repita. Límite por IP: 60 lecturas y 20 bajas por minuto. Un token desconocido o mal formado responde 404.
- La baja es del consentimiento de marketing del contacto, el mismo de WhatsApp: quien se da de baja por correo tampoco recibe campañas de WhatsApp. Separar el consentimiento por canal queda para más adelante.
