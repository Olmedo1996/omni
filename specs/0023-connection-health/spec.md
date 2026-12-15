# 0023 · Salud de las conexiones: comprobación periódica, avisos y rotación (0017 parte 2)

**Estado:** Approved · **Módulo dueño:** integrations (con los adaptadores de channels) · **Depende de:** 0017, 0020, 0021 · **Fecha:** 2026-12-14

## 1. Problema
La 0017 dio a los administradores la pantalla de diagnóstico de webhooks y el reintento de recibos fallidos, pero solo **cuando el administrador la abre**, y solo mira lo que ya llegó. Quedan cuatro huecos, los mismos que la 0017 dejó en su §9 y que el hito de beta privada (H3) pide cerrar:

1. **Nadie comprueba las credenciales hasta que falla un envío.** Un token de WhatsApp revocado o un bot de Telegram cuyo webhook apunta a otro sitio se descubren cuando un cliente se queja.
2. **Nadie avisa.** Si un canal deja de recibir mensajes, o su número de WhatsApp baja de calidad, el administrador no se entera si no abre la pantalla.
3. **El token de la URL del webhook no se puede cambiar.** Si la URL se filtra (un log de proxy, una captura), la única salida es borrar y volver a crear la bandeja.
4. **Las credenciales cifradas no se pueden pasar a una clave nueva.** El keyring ya admite varias claves (`credcrypt.Keyring`), pero las filas antiguas se quedan con la clave vieja para siempre.

Chatwoot resuelve el primero a medias (WhatsApp cada 6 h, nada en Telegram), guarda el estado de «reautorizar» solo en Redis y no tiene aviso por silencio ni periodo de gracia al rotar ([chatwoot-connection-health §3](../../docs/research/chatwoot-connection-health.md#3-garantías-y-fallos)).

## 2. Objetivos / No objetivos
**Objetivos**
- Comprobar cada conexión activa de forma periódica y a petición, con el proveedor (WhatsApp: número, cuenta y token; Telegram: bot y webhook).
- Un estado de salud por conexión en PostgreSQL (`ok`, `warning`, `problem`), visible en la lista de bandejas y en el detalle, que combina la comprobación con la salud de webhooks de la 0017.
- Avisar a los administradores **una sola vez por cambio de estado** (y otra al recuperarse).
- Aviso opcional por silencio: «esta bandeja no recibe nada desde hace N horas».
- Rotar el token de la URL del webhook con periodo de gracia; en Telegram, volver a registrar el webhook solo.
- Re-cifrar las credenciales con la clave activa del keyring, en segundo plano.

**No objetivos**
- Centro de notificaciones y preferencias por persona (spec de notificaciones, F4). Aquí: aviso en la app y email a los administradores.
- Reautorización por OAuth (Facebook, Instagram, email de Microsoft): esos canales aún no existen.
- Sincronizar plantillas de WhatsApp (ya en la 0020) y métricas de entrega saliente (reportes, F4).
- Alertas para el operador de la plataforma (SLO, F4).

## 3. Actores, tenant y permisos
- **Administrador** (`inboxes.manage`): ve la salud, pide una comprobación, cambia el umbral de silencio y rota el token. Recibe los emails.
- **Supervisor y agente:** ven solo el punto de color en la bandeja (sin detalles) para saber que algo no va; la API de detalle responde `403`.
- **Job periódico:** recorre las empresas con `tx.WithoutTenant` solo para listar empresas, y comprueba cada conexión dentro de `tx.WithTenant` de su empresa, como la retención de recibos de la 0017.
- El tenant de la URL sale de la sesión; una bandeja de otra empresa responde `404`.

## 4. Flujos
### Principal: comprobación periódica
1. Un job periódico, cada hora, encola `integrations.check_connection` para las conexiones activas cuya próxima comprobación ya venció (`next_check_at <= now()`), las más antiguas primero y con un tope por pasada. El job es único por conexión mientras no termine.
2. El job reclama la comprobación en una transacción corta (§6), lee y descifra las credenciales, y **fuera de la transacción** llama al proveedor:
   - **WhatsApp:** datos del número (estado, calidad, estado del nombre, nivel de límite) y, si Graph lo permite con ese token, la fecha de caducidad del token. Un `190` es token inválido.
   - **Telegram:** `getMe` (token válido y mismo bot) y `getWebhookInfo` (la URL coincide con la nuestra, último error de entrega y su hora, updates pendientes). Un `401` es token inválido.
3. En otra transacción guarda el resultado, calcula el estado (§5) y la próxima comprobación, y si el estado cambió encola el aviso (§5.3) en la misma transacción.
4. Un token inválido usa el mecanismo de la 0020 §6: `credentials_state = invalid` condicionado por `credentials_version`, así que un token nuevo pegado mientras tanto no se marca como inválido.

### A petición
- **«Comprobar ahora»** en la pestaña Salud: `POST …/health/check` encola el mismo job con prioridad y responde `202`. Como mucho una vez por minuto por conexión (`429` si no).
- Pegar credenciales nuevas (`PUT …/credentials`) o volver a registrar el webhook de Telegram dispara también una comprobación.

### Silencio
- Si la bandeja tiene umbral (`silence_alert_hours`) y el último recibo es más antiguo que el umbral, el estado pasa a `warning` con motivo `silent`. Una bandeja que nunca recibió nada no cuenta como silenciosa (sigue en `waiting` de la 0017).

### Rotar el token del webhook
1. El administrador pulsa **«Cambiar la URL del webhook»** y confirma.
2. omni genera un token nuevo y, en una sola sentencia, guarda el nuevo como actual y el anterior como **previo con fecha de fin** (periodo de gracia, §15 P4).
3. **Telegram:** después del commit vuelve a llamar a `setWebhook` con la URL nueva y un `secret_token` nuevo (como la 0021). **WhatsApp:** la pantalla muestra la URL nueva y los pasos para pegarla en Meta; el token de verificación no cambia.
4. Durante la gracia, los webhooks con el token anterior se aceptan y se registran como `legacy_token` en el recibo. El primer evento que llega con el token nuevo, o el fin del plazo, anula el anterior.

### Re-cifrado
- Si el keyring tiene una clave activa distinta de la de alguna fila, un job periódico vuelve a cifrar en lotes las credenciales, el token del webhook y los secretos de SSO (`sso_providers`) con la clave activa. Sin red; cada lote en su transacción con `FOR UPDATE SKIP LOCKED`.

### Fallos
- Proveedor caído, `5xx` o tiempo agotado: el resultado es `unknown` para esa comprobación; el estado anterior se mantiene y se reintenta antes (backoff corto). Tres `unknown` seguidos pasan a `warning` con motivo `check_failing`.
- Límite del proveedor (`429`): se respeta `Retry-After` para la próxima comprobación.

## 5. Reglas de negocio e invariantes
### 5.1 Estados
| Estado | Cuándo |
|---|---|
| `problem` | Token inválido; webhook de Telegram apuntando a otra URL; número de WhatsApp bloqueado, restringido, desconectado o borrado; recibos `failed` en la ventana (salud `failing` de la 0017) |
| `warning` | Calidad del número amarilla o roja; token que caduca en menos de 5 días; errores recientes de entrega en `getWebhookInfo`; silencio por encima del umbral; recibos `pending` de más de 15 min (`backlog` de la 0017); tres comprobaciones sin respuesta |
| `ok` | Ninguno de los anteriores |

El estado es el peor de los motivos; la respuesta lista todos los motivos activos (códigos fijos, §7).

### 5.2 Qué se guarda
Solo campos de una lista blanca: estado y calidad del número, estado del nombre, nivel de límite, fecha de caducidad del token, si la URL de Telegram coincide, número de updates pendientes y hora del último error. **Nunca** el texto del error del proveedor sin filtrar, tokens, el número completo del contacto ni contenido de mensajes.

### 5.3 Avisos
- Un aviso por **cambio** de estado hacia `problem` (y, según §15 P3, hacia `warning`), y otro al volver a `ok`. Repetir la misma comprobación con el mismo estado no avisa.
- El aviso es: punto de color en la bandeja para todos sus miembros, banner en el detalle para administradores, evento realtime `inbox.health_changed` y email a los administradores de la empresa (§15 P3).
- El email dice qué bandeja, qué pasa en palabras simples y el enlace a la pestaña Salud. No incluye tokens ni el mensaje crudo del proveedor.

## 6. Concurrencia e idempotencia
| Situación | Mecanismo |
|---|---|
| Dos comprobaciones de la misma conexión (periódica y manual) | Job único por conexión mientras no termine; además, reclamo con `UPDATE connection_health SET check_started_at = now() WHERE connection_id = $1 AND (check_started_at IS NULL OR check_started_at < now() - interval '5 minutes') RETURNING …`. Quien no reclama, termina sin llamar al proveedor |
| Resultado viejo encima de uno nuevo | La escritura del resultado lleva `AND check_started_at = $reclamado` (misma idea que Chatwoot, en PostgreSQL) |
| Aviso duplicado | `UPDATE … SET notified_state = $nuevo WHERE notified_state IS DISTINCT FROM $nuevo` y el `InsertTx` del email en la misma transacción: 0 filas, ningún aviso |
| Token pegado mientras la comprobación lo rechaza | `credentials_state = invalid` solo con `AND credentials_version = $leída` (0020 §6) |
| Dos rotaciones a la vez | `UPDATE … WHERE id = $1 AND version = $v`; la segunda recibe `409 stale_connection` |
| Webhook con el token anterior durante la gracia | Búsqueda por hash del token actual o del previo no vencido; el procesamiento sigue siendo idempotente por `provider_event_id` (0010) |
| Re-cifrado a la vez que un cambio de credenciales | `FOR UPDATE SKIP LOCKED` por lote y `AND credentials_version = $leída`: una fila cambiada mientras tanto se salta y se re-cifra en la siguiente pasada |
| Llamadas de red | Nunca dentro de una transacción: reclamar, llamar fuera, guardar |

## 7. Contratos
- `GET /api/v1/inboxes/{id}/health` (`inboxes.manage`) → `{ state, reasons: [{ code, since }], checked_at, next_check_at, provider: {…lista blanca…}, webhooks: {…resumen de la 0017…}, silence_alert_hours }`.
- `POST /api/v1/inboxes/{id}/health/check` → `202`; `429 check_too_soon` con `Retry-After`.
- `PATCH /api/v1/inboxes/{id}` acepta `silence_alert_hours` (`null` o 1–168).
- `POST /api/v1/inboxes/{id}/connection/webhook-token/rotate` → `200 { webhook_url, previous_valid_until }`; `409 stale_connection`.
- `GET /api/v1/inboxes` gana `health_state` (`ok|warning|problem`) para cualquier miembro.
- Códigos de motivo: `credentials_invalid`, `token_expiring`, `webhook_moved`, `delivery_errors`, `phone_restricted`, `quality_low`, `silent`, `receipts_failing`, `receipts_backlog`, `check_failing`.
- Realtime: `inbox.health_changed { inbox_id, state }` a los miembros de la bandeja.
- Jobs: `integrations.schedule_health_checks` (periódico, cada hora), `integrations.check_connection` (único por conexión), `integrations.reencrypt_credentials` (periódico, diario), email de aviso con el mecanismo de emails de identity.

## 8. Datos
Migración nueva:
- `connection_health` (RLS por `tenant_id`): `connection_id` (PK, FK), `state`, `reasons jsonb` (códigos y desde cuándo), `provider jsonb` (lista blanca §5.2), `checked_at`, `check_started_at`, `next_check_at`, `unknown_streak smallint`, `notified_state`, `updated_at`. Índice `(next_check_at)` para el job periódico.
- `channel_connections`: `webhook_token_prev_hash bytea NULL`, `webhook_token_prev_until timestamptz NULL`, índice único parcial sobre `webhook_token_prev_hash` cuando no es nulo.
- `inboxes`: `silence_alert_hours smallint NULL CHECK (silence_alert_hours BETWEEN 1 AND 168)`.
- `webhook_receipts`: `via_previous_token boolean NOT NULL DEFAULT false`.
- Retención: `connection_health` es una fila por conexión (se sobrescribe); se borra con la conexión.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (@ v4.20.3) | omni | Por qué cambia |
|---|---|---|---|
| Salud del número de WhatsApp | JSON en el canal, cada 6 h (`health_service.rb`, `health_sync_scheduler_job.rb`) | Fila `connection_health` para todos los canales | Un solo modelo para WhatsApp, Telegram y los que vengan |
| «Hay que reautorizar» | Marca y contador en Redis (`reauthorizable.rb`) | `credentials_state` y `connection_health.state` en PostgreSQL | No se pierde con Redis y se puede consultar |
| Telegram | Solo `getMe` al crear | `getMe` + `getWebhookInfo` periódicos | Detecta un webhook movido o con errores |
| Silencio | No existe | Umbral opcional por bandeja | El canal caído se ve antes que la queja del cliente |
| Rotar secretos | Inmediato (`inbox_secret_management.rb`) | Periodo de gracia | No se pierden eventos en vuelo |
| Cambio de clave de cifrado | No existe | Job de re-cifrado | Se puede retirar una clave comprometida |

## 9. UX
- **Lista de bandejas y menú lateral:** punto verde, ámbar o rojo con texto accesible («Funciona», «Revisar», «Con problemas»). Sin color como única señal.
- **Detalle de la bandeja, pestaña Salud** (une la pestaña Webhooks de la 0017): tarjeta de estado con los motivos en frases simples y qué hacer en cada uno («Pega un token nuevo», «El webhook de tu bot apunta a otro sitio: Registrar de nuevo»), última y próxima comprobación, «Comprobar ahora», datos del número o del bot, umbral de silencio y la tabla de recibos de la 0017 debajo.
- **Banner** en el detalle cuando el estado es `problem`, con el botón de la acción que lo arregla.
- **Rotar:** en la pestaña Conexión, «Cambiar la URL del webhook» con confirmación que explica la gracia; para WhatsApp, la URL nueva con botón de copiar y los pasos en Meta.
- Estados: cargando, sin comprobar todavía («Primera comprobación en curso»), error de red. Textos es/en.

## 10. Observabilidad y auditoría
- Métricas: comprobaciones por proveedor y resultado, duración de la llamada, conexiones por estado, avisos enviados.
- Logs estructurados con ids y códigos (`connection.health_changed`, `connection.webhook_token_rotated`, `credentials.reencrypted` con el número de filas), nunca tokens ni respuestas del proveedor.
- La rotación y el cambio de umbral quedan como eventos de seguridad (quién y cuándo).

## 11. Tests
- **Unitarios:** cálculo del estado a partir de motivos; lista blanca del proveedor; reglas de silencio y de `unknown` repetidos.
- **Integración** (Testcontainers + falsos de Meta y Telegram ampliados): comprobación periódica que pasa a `problem` con `190`/`401`; webhook de Telegram movido; calidad roja → `warning`; vuelta a `ok` → un aviso de recuperación; rotación con gracia (token viejo aceptado y marcado, luego rechazado); re-cifrado con dos claves.
- **Concurrencia:** 5 comprobaciones a la vez de la misma conexión → una sola llamada al proveedor; resultado viejo no pisa al nuevo; 10 cambios simultáneos al mismo estado → un solo email; dos rotaciones → una `409`; re-cifrado durante un `PUT …/credentials` → la fila queda con la credencial nueva.
- **Aislamiento** (`tests/isolation`): `getInboxHealth`, `checkInboxHealth`, `rotateWebhookToken` contra una bandeja de otra empresa → `404`; el job periódico solo toca la empresa de cada conexión; tabla `connection_health` con RLS.
- **Frontend:** pestaña Salud (cada estado y motivo), punto en la lista, banner, rotación.
- **E2E:** con el falso de Telegram, mover el webhook desde el falso, pulsar «Comprobar ahora», ver «Con problemas», pulsar «Registrar de nuevo» y volver a «Funciona».

## 12. Criterios de aceptación
- [ ] Dado un token de Telegram revocado, cuando corre la comprobación, entonces la bandeja pasa a «Con problemas», los administradores reciben un email y la pestaña pide un token nuevo.
- [ ] Dado un bot cuyo webhook apunta a otra URL, cuando se comprueba, entonces el motivo es `webhook_moved` y «Registrar de nuevo» lo arregla.
- [ ] Dado un número de WhatsApp con calidad roja, entonces la bandeja queda en «Revisar» con ese motivo.
- [ ] Dada una bandeja con umbral de 2 h sin recibos desde hace 3 h, entonces queda en «Revisar» por silencio.
- [ ] Dado el mismo problema en 10 comprobaciones seguidas, entonces solo hay un email; al arreglarse, uno más de recuperación.
- [ ] Dada una rotación, cuando llega un webhook con el token anterior dentro del plazo, entonces se procesa; después del plazo, `404`.
- [ ] Dada una clave nueva en el keyring, cuando corre el re-cifrado, entonces ninguna fila queda con la clave anterior y todo sigue funcionando.
- [ ] Un agente ve el punto de color pero recibe `403` en el detalle.

## 13. Rollout
- Migración compatible hacia atrás. Las conexiones existentes empiezan sin fila de salud y se comprueban en la primera pasada.
- Variable `HEALTH_CHECKS_ENABLED` (encendida por defecto; se puede apagar si un proveedor limita).
- Los falsos (`make whatsapp-fake`, `make telegram-fake`) ganan los endpoints de salud y una forma de simular calidad roja, token revocado y webhook movido.

## 14. Clarificaciones
- P: ¿La pantalla de diagnóstico de webhooks falta? → R: No, existe desde la 0017 (parte 1). Esta spec es la parte 2 (2026-12-14).
- P: ¿Qué se decide en §15? → R: Diego aprobó las 6 recomendaciones (2026-12-14): comprobar cada 6 h más «Comprobar ahora»; silencio apagado por defecto con umbral por bandeja; aviso siempre en la app y email solo al pasar a `problem` y al recuperarse; gracia de 24 h al rotar; re-cifrado incluido; calidad amarilla o roja como `warning`, número bloqueado, restringido o desconectado como `problem`.
- Implementación (2026-12-15): además de los cuatro estados de §5.1 hay `unknown` para una bandeja que todavía no se comprobó; pasar de `unknown` a `ok` no avisa.
- Implementación (2026-12-15): `HEALTH_CHECKS_ENABLED` solo apaga los trabajos periódicos (comprobación cada 6 h, silencio, recibos). «Comprobar ahora», la rotación y el re-cifrado funcionan igual. El re-cifrado de credenciales y de secretos OIDC corre al arrancar y cada 24 h.
- Implementación (2026-12-15): el silencio con 0 horas queda apagado, igual que vacío. Los estados `FLAGGED` y `RATE_LIMITED` de Meta cuentan como `quality_low`.
- Implementación (2026-12-15): en lugar de un bloque de webhooks, la salud resume los recibos (fallidos en 24 h, pendientes de más de 15 min, último recibido), que ya tenía la 0017.
- Implementación (2026-12-15): al rotar, Telegram conserva su `secret_token` y solo cambia la URL; en WhatsApp también cambia el token de verificación, que hay que pegar en Meta. Rotar sube `credentials_version`, así que otra rotación a la vez responde `stale_connection`.
- Implementación (2026-12-15): el evento en tiempo real `inbox.health_changed` lleva solo `inbox_id`. Los ajustes no escuchan el tiempo real (solo la página de conversaciones lo abre), así que la pestaña Salud consulta cada 30 s, y cada 3 s mientras comprueba. «Comprobar ahora» se registra como evento de auditoría y el trabajo es único también mientras corre.
- Implementación (2026-12-15): «Cambiar URL» está en la pestaña Conexión, junto a la URL que cambia; la pestaña Salud muestra el estado, los motivos, los recibos y el aviso de silencio.

## 15. Preguntas abiertas (decididas el 2026-12-14 con la recomendación)
1. **Frecuencia de la comprobación.** Opciones: cada hora, cada 6 h, cada 24 h. **Recomiendo cada 6 h por conexión** más «Comprobar ahora»: es lo que hace Chatwoot, y Meta limita las llamadas.
2. **Aviso por silencio.** Opciones: apagado por defecto con umbral por bandeja; encendido con un valor fijo. **Recomiendo apagado por defecto y que cada bandeja elija sus horas**: un canal tranquilo de noche no debe disparar avisos falsos.
3. **Cómo avisar.** Opciones: solo en la app; app + email a administradores en cada cambio a `problem` o `warning`; app + email solo para `problem`. **Recomiendo app siempre y email solo al pasar a `problem` y al recuperarse**, para que el email no se vuelva ruido.
4. **Periodo de gracia al rotar el token del webhook.** Opciones: sin gracia, 1 h, 24 h. **Recomiendo 24 h** (o hasta el primer evento con el token nuevo): da tiempo a cambiar la URL en Meta sin perder mensajes.
5. **Re-cifrado de credenciales en esta spec.** Opciones: incluirlo; dejarlo para la spec de producción self-hosted. **Recomiendo incluirlo**: es pequeño, sin red, y hace falta antes de tener datos reales con una clave que algún día haya que retirar.
6. **Calidad del número de WhatsApp.** Opciones: solo mostrarla; contarla como `warning`; contarla como `problem`. **Recomiendo amarilla o roja como `warning`** y bloqueado, restringido o desconectado como `problem`: la calidad baja avisa antes de que Meta limite el número.
