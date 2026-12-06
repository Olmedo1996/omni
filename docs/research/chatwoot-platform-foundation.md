# Chatwoot · base de plataforma (aislamiento, rate limit, jobs, observabilidad)

**Fecha:** 2026-12-06 · **Para:** spec 0002 `platform-foundation` · **Fuente:** copia local de Chatwoot (rama develop, v4.11.2-1416-gc9204f1e84). Solo hechos; las decisiones están en la spec.

## Aislamiento entre cuentas
- Cada tabla de negocio lleva `account_id` y el filtrado se hace **solo en el código de la aplicación** (asociaciones de `Current.account`, `default_scope` en algunos modelos). No usa Row Level Security de PostgreSQL.
- Consecuencia: un olvido en una consulta, un job o una exportación expone datos de otra cuenta sin que la base de datos lo impida. Ver [chatwoot-issues.md](chatwoot-issues.md) para el historial de fugas entre cuentas.
- **Mejora en omni:** filtrado en la aplicación **y** RLS con rol de aplicación sin privilegios (defensa en profundidad, ADR-0006).

## Rate limit
- `rack-attack` (`config/initializers/rack_attack.rb`) con contadores en Redis.
- Límite global por IP: `RACK_ATTACK_LIMIT` (por defecto 3000 peticiones por minuto). El endpoint de salud está en lista blanca para no tocar Redis.
- Límites específicos para login (5 cada 5 min por IP, 10 cada 15 min por email), recuperación de contraseña, reenvío de confirmación y login de superadmin.
- IPs de confianza configurables (`RACK_ATTACK_ALLOWED_IPS`).
- **Para omni:** el patrón "límite general por IP + límites estrictos por acción sensible" es bueno y se copia. Los límites de login son de la spec 0003; la 0002 deja la pieza reutilizable y el límite general.

## Jobs
- Sidekiq sobre Redis (`config/sidekiq.yml`) con colas por prioridad estricta: una cola baja solo se procesa si las altas están vacías, así que puede quedarse sin atender con carga.
- El job se encola después del commit, fuera de la transacción: si el proceso cae entre medias, el evento se pierde (problema descrito en [02](../plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md)).
- **Mejora en omni:** River en PostgreSQL con `InsertTx` dentro de la misma transacción (ADR-0016) y colas con concurrencia propia en vez de prioridad estricta.

## Observabilidad
- Inicializadores `sentry.rb` y `datadog.rb`: errores a Sentry y APM propietario opcional.
- **Para omni:** OpenTelemetry estándar (trazas y métricas) exportable a cualquier backend, con Grafana LGTM en desarrollo (ADR-0011).

## Errores de la API
- Respuestas de error con formas distintas según el controlador (`{ error: … }`, `{ message: … }`, listas de errores de ActiveRecord). No hay un código estable que el frontend pueda traducir.
- **Mejora en omni:** un único formato RFC 9457 (problem+json) con `code` estable, `trace_id` y lista de errores por campo.
