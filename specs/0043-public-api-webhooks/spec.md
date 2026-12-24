# 0043 · API pública con claves y webhooks salientes

**Estado:** Approved · **Módulo dueño:** `integrations` (nuevo submódulo `apikeys` y `outbound`) · **Fecha:** 2026-12-24

## 1. Problema
Hoy solo el panel usa la API: no hay forma segura de que otro sistema (un CRM, una tienda, un script) lea o cree conversaciones y contactos, ni de que omni avise a ese sistema cuando algo pasa. Chatwoot lo resuelve con un token por persona que lo puede todo y webhooks que se pierden si fallan (ver `docs/research/chatwoot-api-webhooks.md`).

## 2. Objetivos / No objetivos
Objetivos:
- Claves de API de la empresa, con nombre, permiso de solo lectura o lectura y escritura, caducidad y último uso, guardadas como hash.
- La misma API `/api/v1` que usa el panel, autenticada con la clave, sin CSRF ni cookie.
- Webhooks salientes firmados, con reintentos, historial de entregas de 7 días, reenvío y pausa automática de un destino caído.
- Un cuerpo versionado (`omni.v1`) y documentado, que no cambia con el modelo interno.

No objetivos: OAuth para aplicaciones de terceros, claves por persona, bots de agente, eventos de escritura («escribiendo»), webhooks por bandeja con su propio formato.

## 3. Actores, tenant y permisos
- Nuevo permiso `integrations.manage` (solo administradores): crear, ver y revocar claves y webhooks.
- La clave pertenece a la empresa, no a una persona. La crea un administrador y queda registrado quién.
- La clave actúa con el rol **Agente** en todas las bandejas de la empresa (no administra nada) más, si se elige, **solo lectura** (solo GET, HEAD). Nunca accede a: claves y webhooks, inicio de sesión y SSO, dos pasos, miembros e invitaciones, IA y facturación.
- El tenant sale de la clave, nunca de una cabecera ni del cuerpo.

## 4. Flujos
### Principal
1. Un administrador va a **Ajustes → Integraciones → Claves de API → Nueva clave**: nombre, permiso y caducidad (30, 90, 365 días o sin caducidad; por defecto 90). Ve la clave **una sola vez**.
2. El sistema externo llama a `/api/v1/...` con `Authorization: Bearer omni_<id>_<secreto>`.
3. Un administrador crea un webhook: URL, eventos y, opcionalmente, bandejas. Ve el secreto una vez; puede rotarlo.
4. Cuando pasa un evento, omni encola una entrega; la manda con su firma; el destino responde 2xx y queda registrada.

### Alternativos y de fallo
- Clave revocada, caducada o mal escrita: 401 `invalid_api_key`, sin decir cuál.
- Clave de solo lectura que escribe: 403 `read_only_key`. Ruta prohibida para claves: 403 `forbidden`.
- Destino que falla (no 2xx, más de 10 s o sin conexión): reintento a 1 min, 5 min, 30 min, 2 h, 6 h y 12 h; después queda **fallida**.
- Un webhook cuyas entregas fallan todas durante 3 días seguidos se **pausa** y avisa a los administradores (campana y correo). Se reanuda a mano.
- URL a una red privada o interna: se rechaza al guardar y al enviar, salvo con `WEBHOOK_ALLOW_PRIVATE_NETWORK=true` (solo desarrollo).

## 5. Reglas de negocio e invariantes
1. El secreto de la clave solo se guarda como SHA-256; el `id` público (12 caracteres) sirve para buscarla. Comparación en tiempo constante.
2. Hasta 20 claves activas y 20 webhooks por empresa. Nombre de 1 a 80 caracteres, único entre las activas.
3. `last_used_at` se actualiza como mucho una vez por minuto por clave.
4. Límite de 600 pedidos por minuto por clave (429 con `Retry-After`), aparte del límite por IP.
5. Eventos de webhook: `conversation.created`, `conversation.status_changed`, `conversation.assigned`, `message.created` (entrantes y salientes, nunca notas privadas), `contact.created`, `contact.updated`, `csat.received`.
6. Cada entrega lleva `X-Omni-Event`, `X-Omni-Delivery` (uuid, el mismo en cada reintento) y `X-Omni-Signature: t=<unix>,v1=<hex HMAC-SHA256(secreto, "t.cuerpo")>`. El destino debe rechazar `t` de más de 5 minutos.
7. El cuerpo: `{"version":"omni.v1","event":…,"id":<delivery>,"created_at":…,"tenant_id":…,"data":{…}}`, con identificadores y campos documentados en OpenAPI (`components/schemas/Webhook*`).
8. Tras rotar el secreto, el anterior sigue firmando junto al nuevo durante 24 h (dos valores `v1` en la cabecera).
9. Si quien creó la clave deja la empresa, la clave sigue hasta que un administrador la revoca; la lista muestra quién la creó.
10. Si la empresa exige dos pasos, las claves siguen funcionando: no son personas.

## 6. Concurrencia e idempotencia
- La entrega se encola con `InsertTx` en la misma transacción que el evento; una por (webhook, evento), única en River.
- Reintentos con el mismo `X-Omni-Delivery`: el destino puede deduplicar.
- Rotar el secreto y revocar usan `version` (409 en conflicto).
- La pausa automática usa `FOR UPDATE` sobre el webhook; dos entregas fallidas a la vez no la duplican.

## 7. Contratos
- Panel (tag `integrations`): `GET/POST /api/v1/api-keys`, `DELETE /api/v1/api-keys/{id}`; `GET/POST /api/v1/webhooks`, `GET/PUT/DELETE /api/v1/webhooks/{id}`, `POST /api/v1/webhooks/{id}/rotate-secret`, `POST /api/v1/webhooks/{id}/test`, `GET /api/v1/webhooks/{id}/deliveries`, `POST /api/v1/webhooks/{id}/deliveries/{delivery}/redeliver`, `POST /api/v1/webhooks/{id}/resume`.
- Errores: 401 `invalid_api_key`, 403 `read_only_key`, 409 `version_conflict`, 409 `limit_reached`, 422 validación (`url` `private_network`, `events` `required`), 429.
- Documentación pública de la API: la misma OpenAPI, con una sección de autenticación por clave y los esquemas de los eventos.

## 8. Datos
- `api_keys`: tenant, id público, hash, nombre, solo lectura, caduca, creada por, `last_used_at`, revocada en. RLS.
- `webhooks`: tenant, nombre, URL, eventos, bandejas, secreto cifrado (keyring), secreto anterior y hasta cuándo, estado (activo, pausado), `version`. RLS.
- `webhook_deliveries`: tenant, webhook, evento, cuerpo, intentos, último código, duración, error corto, estado, fechas. Se borran a los 7 días.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@ v4.21.0) | omni | Por qué cambia |
|---|---|---|---|
| Token | `access_tokens.token`, uno por persona, en claro | Claves de empresa, hash, solo lectura opcional, caducidad, último uso | Un token filtrado no lo puede todo para siempre |
| Firma | `X-Chatwoot-Signature: sha256=…` con timestamp | `X-Omni-Signature: t=…,v1=…`, dos firmas durante la rotación | Rotar sin cortar |
| Reintentos | Ninguno en webhooks de cuenta | 6 reintentos en 21 h | No se pierden entregas |
| Historial | Solo el log del servidor | Entregas de 7 días, reenvío, prueba | Saber qué pasó |
| Destino caído | Sigue para siempre | Pausa a los 3 días y aviso | No martillar ni ocultar el fallo |
| Cuerpo | `webhook_data` del modelo | `omni.v1` documentado | Estable para quien integra |

## 9. UX
- **Ajustes → Integraciones** con dos pestañas: **Claves de API** (lista con nombre, permiso, caducidad, último uso; nueva; revocar con confirmación) y **Webhooks** (lista con estado y última entrega; formulario; secreto una vez; **Probar**, **Rotar secreto**, **Reanudar**; historial de entregas con código, duración y **Reenviar**).
- Estados vacíos con un enlace a la guía; errores por campo; nada de la clave ni del secreto después del primer diálogo.

## 10. Observabilidad y auditoría
- Métricas: `omni.api_key.requests` (por resultado), `omni.webhook.deliveries` (por resultado), `omni.webhook.paused`.
- Logs sin cuerpos ni secretos: id de clave, id de webhook, código y duración.
- Auditoría: crear y revocar claves, crear, cambiar, rotar, pausar y reanudar webhooks.

## 11. Tests
- Unitarios: formato y verificación de la clave, firma, reglas de URL, cálculo de reintentos y pausa.
- Integración: un pedido con clave lee y escribe; solo lectura recibe 403 al escribir; revocada 401; un evento genera la entrega firmada a un servidor de prueba; reintento y pausa.
- Aislamiento: todas las operaciones nuevas, los trabajos de entrega y purga, y que una clave de A no lea nada de B.
- E2E: crear una clave y un webhook, probarlo y ver la entrega en el historial.

## 12. Criterios de aceptación
- [ ] Dada una clave de solo lectura, cuando hace POST, entonces 403 `read_only_key`.
- [ ] Dada una clave revocada, cuando llama a la API, entonces 401.
- [ ] Dado un webhook con `message.created`, cuando entra un mensaje, entonces el destino recibe un POST firmado que verifica con el secreto.
- [ ] Dado un destino que responde 500, cuando pasan los reintentos, entonces la entrega queda fallida en el historial y puede reenviarse.
- [ ] Dado un destino que falla 3 días, entonces el webhook se pausa y los administradores reciben un aviso.

## 13. Rollout
Sin flag. Dos PR: (1) claves de API y autenticación; (2) webhooks salientes. Nada cambia para quien no crea claves ni webhooks.

## 14. Clarificaciones
- 2026-12-24 · Diego pidió que la sesión revise y apruebe sus propias recomendaciones («Continúa automáticamente»). Decisiones tomadas:
  - P: ¿Claves por persona o por empresa? → R: por empresa, creadas por administradores; actúan como agente. Las personales (como Chatwoot) dan los permisos de alguien a un script y se rompen cuando esa persona se va.
  - P: ¿Alcances finos por recurso? → R: solo lectura o lectura y escritura. Alcances por recurso quedan para cuando alguien los pida.
  - P: ¿Caducidad por defecto? → R: 90 días, con opción sin caducidad.
  - P: ¿Reintentos? → R: 6, durante unas 21 h, con el mismo id de entrega.
  - P: ¿Cuánto se guarda el historial? → R: 7 días, con el cuerpo para poder reenviar.
  - P: ¿Pausar destinos caídos? → R: sí, a los 3 días de fallos seguidos, con aviso.
  - P: ¿Webhooks por bandeja? → R: un filtro de bandejas opcional en el mismo webhook.
  - P: ¿Notas privadas en `message.created`? → R: no.

## 15. Preguntas abiertas
Ninguna.

## 16. Decisiones de implementación (parte 1: claves de API)
- Módulo propio `apikeys`, no un submódulo de integraciones: las claves tienen su tabla, su autenticador y su límite, y los webhooks de la parte 2 viven aparte.
- El token lleva la empresa dentro (`omni_` + base64url de 16 bytes de empresa y 32 aleatorios: 69 caracteres en total). Omni busca por la huella SHA-256, que es única; no hace falta un id público separado.
- Cada clave es su propio usuario de servicio (`key-<id>@api-keys.omni.invalid`, sin contraseña, nunca entra al panel). Así lo que hace queda a nombre de la clave en el historial de la conversación sin tocar los módulos que registran autores.
- La clave entra como un miembro sintético con rol de administrador para ver todas las bandejas, y dos topes lo limitan: `APIKeyMay` en `Authorize` (solo permisos de lectura y `contacts.write`, `conversations.write`) y una lista de rutas permitidas en el middleware de la clave (la IA y el copiloto quedan fuera). Un permiso que falte en cualquiera de los dos responde 403.
- Sin tabla de auditoría: crear, revocar y el primer rechazo de una clave dejan una línea de log con la empresa, el id de la clave y quién lo hizo, nunca el secreto.
- `last_used_at` se escribe como mucho una vez por minuto por clave, para no escribir en cada llamada.
- En la conversación, un autor desconocido ahora se muestra como «Alguien del equipo» y no como «Tú».

## 17. Decisiones de implementación (parte 2: webhooks salientes)
- Módulo propio `webhooks`. Conversaciones, contactos y encuestas publican sus eventos con un puerto `Webhooks` (`Wants` y `Publish`) en la transacción del cambio: la entrega y su primer intento (`InsertTx`) existen solo si el cambio se confirma. `Wants` evita armar el cuerpo cuando ningún webhook activo oye el evento.
- El cuerpo lo arma el módulo dueño del dato (`conversation`, `message`, `contact`, `csat`) y se guarda tal cual en la entrega, así un reenvío manda los mismos bytes con la misma firma de contenido.
- Cada intento es un trabajo `webhooks.deliver` (entrega, ronda, intento): lee en una transacción, manda sin transacción abierta y registra con un `UPDATE` condicionado al intento, así un trabajo repetido no cuenta dos veces. Los reintentos los agenda el servicio con sus propias esperas, no el backoff de River.
- `failing_since` guarda desde cuándo fallan sin un éxito; un éxito lo borra. La pausa se decide con la fila del webhook bloqueada. Las pruebas (`webhook.test`) no cuentan para la pausa.
- El aviso de pausa reutiliza el correo de alertas de salud de tenancy con el tipo `webhook_paused`; la campana no lleva avisos que no sean de conversaciones.
- Los errores de un intento son códigos fijos (`http_status`, `timeout`, `connection_failed`, `dns`, `tls`, `private_network`, `invalid_url`, `webhook_paused`); nunca se guarda texto del destino.
- Las bandejas de un webhook se comprueban contra la empresa al guardar (422 `inbox_ids` `unknown`).
- `WEBHOOK_ALLOW_PRIVATE_NETWORK` (por defecto false) deja mandar a direcciones locales en desarrollo y en el E2E.
