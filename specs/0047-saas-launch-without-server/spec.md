# 0047 · Lanzamiento sin servidor: licencia, copias a un punto y avisos

**Estado:** Implemented (Diego delegó la aprobación, 2026-12-24) · **Módulo dueño:** `platform` · **Fecha:** 2026-12-24

## 1. Problema
La línea 0035 del backlog (`saas-launch`) junta el despliegue del SaaS, las copias con restauración a un punto (PITR), los avisos sobre SLO, el `LICENSE` y la apertura del repo. Diego todavía no tiene servidores (2026-12-24), así que el despliegue queda para después. Lo demás sirve ya, también a quien instale omni por su cuenta:
- El repo es público desde el 14 de diciembre y no tiene `LICENSE`: sin él, legalmente nadie puede usar el código.
- La instalación propia (spec 0025) hace una copia diaria con `pg_dump`. Si el disco falla a las 17:00, se pierde todo desde la copia de las 03:15.
- Nada avisa al operador cuando los trabajos en segundo plano fallan o se atascan, cuando la copia no se hizo o cuando el archivo del WAL falla. Chatwoot tampoco ([investigación](../../docs/research/chatwoot-saas-launch.md)).

## 2. Objetivos / No objetivos
### Objetivos
- `LICENSE` AGPL-3.0 en la raíz y MIT en el widget, como decidió el ADR-0027, con `CONTRIBUTING.md` y `SECURITY.md`.
- Comprobación de licencias de dependencias en `make check` y en el CI.
- Archivo continuo del WAL en la instalación propia y copia base diaria: restaurar a cualquier minuto de los últimos `BACKUP_KEEP` días con `restore.sh --at`.
- Copia opcional fuera del servidor (S3, Backblaze B2, Cloudflare R2) de la base, el WAL y los adjuntos con la misma orden.
- Avisos por correo al operador de la instalación cuando un chequeo pasa de bien a mal y cuando vuelve a bien.
- `omni ops status`: el estado de los chequeos en la terminal, para quien no tenga correo configurado.
### No objetivos
- Elegir proveedor, contratar servidores o desplegar el SaaS (queda en la línea 0035).
- Cobro, planes y registro público del SaaS.
- Prometheus, Alertmanager o Grafana en el compose: quien los tenga sigue usando OTLP (ADR-0011).
- Espacio en disco del servidor: la base no lo ve; la guía da una línea de cron para vigilarlo.
- CLA automático: se activa cuando llegue la primera contribución externa (ADR-0027).

## 3. Actores, tenant y permisos
- **Operador de la instalación**: quien tiene acceso al servidor y al `.env`. Recibe los avisos en `OPS_ALERT_EMAIL`. No es un rol de ninguna empresa (tenant).
- Los chequeos son globales: miran tablas sin tenant (`river_job`, `pg_stat_archiver`) y nunca leen datos de una empresa. Los avisos no llevan contenido de mensajes ni datos de clientes, solo nombres de tipos de trabajo y números.

## 4. Flujos
### Copias
1. `backup.sh` (cron diario, como hoy) hace la copia lógica, luego una copia base con `pg_basebackup` y borra el WAL archivado más viejo que la copia base más vieja que se conserva.
2. Postgres archiva cada segmento del WAL al volumen `walarchive` en cuanto se llena o cada `archive_timeout` (60 s): se pierde como mucho un minuto.
3. Con `BACKUP_S3_BUCKET` en `.env`, `backup.sh` sube las copias, el WAL y el bucket de adjuntos con `aws s3 sync` (la imagen `aws-cli` que el compose ya usa). Cada `backup.sh` también sube el WAL nuevo.
4. `backup.sh` deja su resultado en `ops_status` (clave `backup`): hora, tamaño y si terminó bien.
### Restaurar a un punto
1. `./scripts/restore.sh --at "2026-12-24 16:59"` (hora del servidor, o con zona `-03:00`).
2. Elige la copia base más nueva anterior a ese momento, para web, api y worker, aparta los datos actuales a `pgdata-antes-<fecha>` (no los borra), extrae la copia base, configura `restore_command` y `recovery_target_time`, y arranca Postgres.
3. Postgres reproduce el WAL hasta ese minuto y se promueve. El script espera a que termine, migra y arranca el resto.
4. Sin `--at`, `restore.sh <dump>` hace lo de hoy.
### Avisos
1. El worker corre `ops.check` cada 5 minutos (job periódico de River, único).
2. Cada chequeo devuelve `ok` o `falla` con un detalle corto. Si cambia respecto de lo guardado en `ops_alerts`, se envía un correo a `OPS_ALERT_EMAIL` (encolado en la misma transacción) y se guarda el nuevo estado.
3. Con el mismo estado no se envía nada; si sigue fallando, se recuerda una vez cada 24 h.
### Alternativos y de fallo
- `archive_command` falla (disco lleno): Postgres reintenta y guarda el WAL; el chequeo `wal_archive` pasa a falla con la hora del último error.
- Sin `OPS_ALERT_EMAIL`: los chequeos corren y se guardan; `omni ops status` los muestra; no se envía correo.
- La base no responde: el job no puede correr; el chequeo lo ve el siguiente que corra, y la caída la ve el healthcheck del compose. No se intenta un correo sin base (no hay de dónde leer el estado).
- El momento pedido es anterior a la copia base más vieja o posterior al último WAL: `restore.sh` lo dice y no toca nada.

## 5. Reglas de negocio e invariantes
- Chequeos (umbral por defecto):
  - `jobs_discarded`: trabajos descartados (agotaron reintentos) en la última hora > 0. Detalle: cuántos por tipo.
  - `jobs_stuck`: trabajos disponibles hace más de 10 minutos sin empezar (worker caído o sin capacidad).
  - `wal_archive`: `pg_stat_archiver` con un error más nuevo que el último archivo correcto. Sin el archivo activo (desarrollo) queda bien.
  - `backup_age`: la última copia correcta tiene más de 26 horas, o la última terminó mal. Sin ninguna copia registrada, falla 26 horas después del primer chequeo.
- Un correo por cambio de estado de cada chequeo, más un recordatorio cada 24 h mientras falle.
- Ningún aviso, log ni línea de `ops_status` lleva contenido de mensajes, datos de contactos ni secretos.
- La copia base y el WAL usan el mismo `BACKUP_KEEP` (días, 7 por defecto).
- `restore.sh --at` nunca borra los datos actuales: los aparta, y la guía dice cómo borrarlos cuando el operador esté seguro.

## 6. Concurrencia e idempotencia
- `ops.check` es periódico. Cada corrida toma un candado de transacción (`pg_advisory_xact_lock`) antes de leer `ops_alerts`, y el correo se encola en esa transacción: dos corridas a la vez se esperan y un cambio de estado manda un solo correo.
- `backup.sh` ya toma un candado de archivo (`lock backup`); `restore.sh` el suyo.
- `archive_command` no pisa un segmento ya archivado (si existe con el mismo contenido devuelve éxito, si es distinto falla), así reintentar es seguro.

## 7. Contratos
- CLI: `omni ops status [--json]` (sale con 1 si algún chequeo falla); `omni ops backup-done --ok|--failed --bytes N` (lo llama `backup.sh`).
- Scripts: `restore.sh --at "<fecha hora>"`; variables `BACKUP_S3_BUCKET`, `BACKUP_S3_ENDPOINT`, `BACKUP_S3_ACCESS_KEY`, `BACKUP_S3_SECRET_KEY`, `BACKUP_S3_REGION`; `OPS_ALERT_EMAIL`.
- Correo: texto plano en es o en (`OPS_ALERT_LOCALE`), asunto «[omni] <chequeo>: falla», «resuelto» o «sigue fallando».
- Sin API HTTP ni eventos realtime nuevos.

## 8. Datos
- `ops_status (key text primary key, value jsonb, updated_at)`: global, sin tenant, sin RLS; solo el rol de la app escribe.
- `ops_alerts (name text primary key, state text check in ('ok','failing'), detail text, since, last_sent_at)`.
- Ambas en la lista de tablas globales del test de esquema.
- Postgres: `wal_level=replica`, `archive_mode=on`, `archive_timeout=60`, `archive_command` hacia `/walarchive`.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Licencia | MIT + `enterprise/` cerrado | AGPL-3.0 + MIT en el widget | Proteger el SaaS sin cerrar nada (ADR-0027) |
| Copias | ninguna | lógica + base + WAL, fuera del servidor opcional | Perder un minuto, no un día |
| Salud | página Instance health, sin avisos | chequeos guardados, correo por cambio, `ops status` | Enterarse antes que los clientes |

## 9. UX
Sin pantallas nuevas. La guía `docs/guides/self-hosting/BACKUPS.md` explica copias, restauración a un punto y la copia externa con Backblaze B2 o R2; `ALERTS.md` explica los avisos y los SLO. Correos y salidas de los scripts en español.

## 10. Observabilidad y auditoría
- Métrica `omni.ops.check_failing` (gauge 0/1 por chequeo) y `omni.ops.alerts_sent`.
- Log por cambio de estado (nombre del chequeo y estado, sin datos).

## 11. Tests
- Unitarios: reglas de cada chequeo con números de ejemplo, decisión de enviar (cambio, recordatorio 24 h, sin cambio).
- Integración: `ops.check` con trabajos descartados y atascados en `river_job`, con copia vieja en `ops_status`; un solo correo por cambio aunque el job corra dos veces a la vez.
- Prueba del compose (`scripts/prod-local.sh smoke`, en el CI): escribe una marca, anota la hora, escribe otra, restaura con `--at` a esa hora y comprueba que está la primera y no la segunda.
- Licencias: `make licenses` en `make check`.
- Aislamiento: `ops_status` y `ops_alerts` como tablas globales; el job declarado como global.

## 12. Criterios de aceptación
- [ ] El repo tiene `LICENSE` AGPL-3.0 y `web/apps/widget/LICENSE` MIT, y `make check` falla con una dependencia de licencia no permitida.
- [ ] Dada una instalación con datos, cuando se restaura a un minuto pasado, entonces están los datos de antes de ese minuto y no los de después, y los datos que había quedan apartados.
- [ ] Con `BACKUP_S3_BUCKET`, `backup.sh` deja en el bucket la copia, el WAL y los adjuntos.
- [ ] Cuando un trabajo se descarta, llega un correo al operador; cuando no hay más en una hora, llega «resuelto»; no llegan correos repetidos.
- [ ] Cuando no hubo copia en 26 horas, llega un aviso.

## 13. Rollout
- Al actualizar, `upgrade.sh` recrea Postgres con el archivo del WAL: el primer `backup.sh` después hace la primera copia base. Hasta entonces `restore.sh --at` dice que no hay copia base.
- `OPS_ALERT_EMAIL` vacío no rompe nada.

## 14. Clarificaciones
- P: ¿Herramienta para PITR (WAL-G, pgBackRest o lo que trae Postgres)? → R: lo que trae Postgres (`archive_command`, `pg_basebackup`, `pg_archivecleanup`): ninguna dependencia nueva ni imagen propia de Postgres; la copia externa usa la imagen `aws-cli` que ya está. (2026-12-24)
- P: ¿Avisos con Prometheus y Alertmanager o desde el worker? → R: desde el worker, por correo con el SMTP que ya está: funciona en un solo servidor sin nada más; OTLP queda para quien tenga Grafana. (2026-12-24)
- P: ¿Cada cuánto archivar? → R: `archive_timeout=60`: como mucho un minuto perdido, unos 16 MB por minuto con actividad y casi nada sin ella (Postgres no fuerza segmentos vacíos). (2026-12-24)
- P: ¿Titular del copyright? → R: «Los autores de omni», sin datos personales; el historial de git dice quién escribió qué. (2026-12-24)
- P: ¿Comprobar licencias con qué? → R: `go-licenses` fijado por versión con `go run` para Go y `pnpm licenses list` para la web, con la lista de licencias permitidas del ADR-0027. (2026-12-24)
- P: ¿Dos PR? → R: sí. PR 1: licencias, copias a un punto, copia externa y su prueba en el compose. PR 2: chequeos, avisos y `omni ops status`. (2026-12-24)

## 15. Preguntas abiertas
- Ninguna. Cuando Diego elija dónde alojar el SaaS, la línea 0035 sigue con el despliegue.
