# Avisos al operador

Omni revisa cada cinco minutos que la instalación esté sana y te escribe cuando algo cambia (spec [0047](../../../specs/0047-saas-launch-without-server/spec.md)). No hace falta Prometheus ni otro servidor: usa el SMTP que ya configuraste.

## Activarlos

En `.env`:

```dotenv
OPS_ALERT_EMAIL=tu-correo@ejemplo.com
OPS_ALERT_LOCALE=es   # o en
```

Luego `docker compose up -d`. Sin `OPS_ALERT_EMAIL` los chequeos corren igual y se ven con `ops status`, pero no llega ningún correo.

## Qué se revisa

| Chequeo | Falla cuando | Qué hacer |
|---|---|---|
| `jobs_discarded` | Un trabajo en segundo plano agotó sus reintentos en la última hora | El correo dice de qué tipo. Mira `docker compose logs worker` |
| `jobs_stuck` | Hay trabajos esperando hace más de 10 minutos | El `worker` no da abasto o está trabado: `docker compose logs worker` y `docker compose restart worker` |
| `wal_archive` | Postgres no pudo archivar el WAL (por ejemplo, disco lleno) | Libera espacio y mira `docker compose logs postgres`; sin archivo no se puede volver a un minuto |
| `backup_age` | La última copia falló, o la última correcta tiene más de 26 horas | Revisa el cron de `./scripts/backup.sh` y su log ([BACKUPS.md](BACKUPS.md)) |

Llega un correo cuando un chequeo empieza a fallar y otro cuando vuelve a estar bien. Si sigue fallando, se recuerda una vez al día. Los correos no llevan datos de ninguna empresa: solo el nombre del chequeo, números y horas.

Una instalación nueva tiene un día para programar la primera copia antes de que `backup_age` falle.

## Ver el estado ahora

```bash
docker compose run --rm cli ops status
docker compose run --rm cli ops status --json   # para otra herramienta
```

Sale con código 1 si algún chequeo falla, así sirve también para tu propio monitoreo.

## SLO

Los objetivos de servicio de [03_ARQUITECTURA](../../plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md) (API p95 < 200 ms en la bandeja, mensaje entrante visible en < 2 s) se miden con OpenTelemetry. Si tienes Grafana u otro destino OTLP, configura `OTEL_EXPORTER_OTLP_ENDPOINT` y crea ahí las alertas. Los chequeos de esta página cubren lo que se puede romper sin que nadie lo note en una instalación de un solo servidor.

## Qué no cubre

- **Espacio en disco**: Omni no lo ve desde la base. Ver [BACKUPS.md](BACKUPS.md#qué-no-cubre).
- **La caída del `worker`, de la base o del servidor entero**: los chequeos corren en el `worker`, así que si no corre nada, nada puede avisar. El compose los reinicia solos (`restart: unless-stopped`); para enterarte de una caída del servidor, un monitor externo gratuito que pida `https://tu-dominio/healthz` cada pocos minutos cubre ese caso.
