# Cómo vigila Chatwoot la salud de las conexiones

> **Para la spec:** [0023 · Salud de las conexiones](../../specs/0023-connection-health/spec.md) · Fecha: **2026-12-14**
> **Versión de referencia:** Chatwoot `v4.20.3` (copia local de solo lectura). No se ha leído `enterprise/`. No se copia código: se describe el comportamiento y se cita `ruta:línea @v4.20.3`.
> **Contexto en omni:** la pantalla de diagnóstico de webhooks y el reintento de recibos fallidos ya existen ([0017](../../specs/0017-connection-health-and-replay/spec.md), parte 1). Este análisis cubre lo que la 0017 dejó en su §9: comprobar las credenciales, avisar antes de que fallen y rotar secretos.

## 1. Flujo observable

**Hechos verificados (ruta:línea @v4.20.3)**

1. **Salud del número de WhatsApp.** Un servicio pide a Graph los datos del número (nombre verificado, estado del nombre, calidad, nivel de límite de mensajes, estado, modo de la cuenta, throughput) y los de la cuenta de empresa, y los guarda en el canal con la hora de la comprobación (`app/services/whatsapp/health_service.rb:20-38,52-64`). Considera «en riesgo» la calidad amarilla o roja y los estados bloqueado, restringido, limitado, marcado, desconectado o borrado (`:39-40`), y solo lo deja en el log al pasar a riesgo (`:58`).
2. **Cuándo se comprueba.** Un job cada hora (`app/jobs/internal/trigger_hourly_scheduled_items_job.rb:5`) encola la comprobación de los canales de WhatsApp Cloud de cuentas activas que no se han comprobado en 6 horas, los más antiguos primero y con un tope por pasada (`app/jobs/channels/whatsapp/health_sync_scheduler_job.rb:4-13`). También se comprueba al abrir la pestaña de salud de la bandeja (`app/controllers/api/v1/accounts/concerns/inbox_health_management.rb:33-49,70-74`).
3. **Escrituras sin pisarse.** El resultado solo se guarda si nadie guardó una comprobación más nueva (`health_service.rb:186-203`): dos comprobaciones a la vez no dejan el dato viejo encima del nuevo.
4. **Errores de autorización.** El código `190` de Graph se marca como error de autorización y la pantalla lo muestra (`health_service.rb:12-14`; `inbox_health_management.rb:35-45`).
5. **«Hay que reautorizar».** Los canales que usan OAuth (Facebook, Instagram, TikTok, email de Microsoft) cuentan los errores de autorización en Redis; al pasar un umbral marcan el canal, mandan un email a los administradores y emiten un evento a la bandeja (`app/models/concerns/reauthorizable.rb:16-48,58-60`). Al reautorizar se borran el contador y la marca (`:68-76`). En el menú lateral la bandeja muestra un aviso para reautorizar (`app/javascript/dashboard/components-next/sidebar/ChannelLeaf.vue:30-31,64-65`).
6. **Telegram.** Solo comprueba el token con `getMe` al crear el canal (`app/models/channel/telegram.rb:85-93`) y registra el webhook en cada guardado (`:95-102`). No hay comprobación periódica, no consulta `getWebhookInfo` y no avisa si el webhook deja de llegar.
7. **Rotar secretos.** Existen acciones para regenerar el secreto de las bandejas API y SMS y el token HMAC del widget y de la API (`config/routes.rb:367-368`; `app/controllers/api/v1/accounts/concerns/inbox_secret_management.rb:4-15`). El cambio es inmediato: no hay periodo de gracia para el secreto anterior.
8. **Cifrado.** Las credenciales usan el cifrado de Active Record con una clave por instalación (`config/application.rb:83-84`). No hay un proceso que vuelva a cifrar con una clave nueva.

**Suposiciones**
- No hemos encontrado aviso por silencio («no llega nada desde hace X horas») en ningún canal fuera de `enterprise/`.

## 2. Modelo de datos

- La salud del número de WhatsApp vive en columnas del canal: un JSON con los campos de Graph, la hora de la última comprobación y el último error (`health_service.rb:186-203`).
- La marca de «hay que reautorizar» y el contador de errores viven **solo en Redis** (`reauthorizable.rb:19-26`): si Redis se vacía, el aviso desaparece aunque el token siga roto.

## 3. Garantías y fallos

| Punto | Qué hace Chatwoot | Consecuencia |
|---|---|---|
| Estado de reautorización | En Redis, no en la BD (`reauthorizable.rb:19-42`) | Se pierde con Redis; no se puede consultar ni auditar |
| WhatsApp con token manual | Error `190` visible al abrir la salud, sin email | El administrador se entera cuando falla un envío o si abre la pestaña |
| Telegram | Sin comprobación periódica (`telegram.rb:85-102`) | Si otro sistema cambia el webhook del bot, los mensajes dejan de llegar sin aviso |
| Silencio de webhooks | Sin aviso | Un canal caído pasa desapercibido hasta que un cliente se queja |
| Rotar un secreto | Cambio inmediato (`inbox_secret_management.rb:4-15`) | Los envíos en curso con el secreto anterior se pierden |
| Comprobaciones concurrentes | Escritura condicionada por la hora (`health_service.rb:186-203`) | Bien resuelto; lo adoptamos con la misma idea en PostgreSQL |

## 4. Qué haremos distinto en omni

- Estado de salud y avisos **en PostgreSQL** (tabla `connection_health`), con el aviso enviado una sola vez por cambio de estado en la misma transacción (spec 0023 §6).
- Comprobación periódica también para **Telegram** con `getWebhookInfo`: detecta un webhook movido, errores de entrega y updates pendientes.
- Aviso por **silencio** opcional por bandeja.
- **Rotación del token del webhook con periodo de gracia**: el token anterior sigue valiendo hasta que llega el primer evento con el nuevo o vence el plazo.
- **Re-cifrado** de credenciales al cambiar la clave activa, en lotes y sin llamadas de red.

## 5. Preguntas abiertas
Ver la spec 0023 §15.
