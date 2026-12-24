# Copias de seguridad y restauración a un minuto

Cómo protege Omni los datos en una instalación propia (spec [0047](../../../specs/0047-saas-launch-without-server/spec.md)). Todo corre desde `deploy/compose`.

## Qué se copia

| Qué | Dónde | Para qué |
|---|---|---|
| Copia lógica (`pg_dump`) | `backups/omni-<fecha>.dump` | Restaurar la base entera o moverla a otro servidor |
| Copia base (`pg_basebackup`) | `backups/base-<fecha>.tar.gz` | Punto de partida para volver a un minuto |
| WAL archivado | volumen `pgdata`, carpeta `walarchive` | Los cambios minuto a minuto desde la copia base |
| Adjuntos | `backups/attachments/` | Imágenes, documentos y audios del servicio `s3` incluido |
| `.env` | **no se copia** | Guárdalo tú, cifrado y fuera del servidor: sin `SECRETS_ENCRYPTION_KEYS` no se descifran las credenciales de los canales |

Postgres archiva el WAL cada minuto con actividad, comprimido. Si el disco no falla, se pierde como mucho un minuto. Se conservan `BACKUP_KEEP` copias de cada tipo (7 por defecto) y el WAL que hace falta para ellas: con una copia diaria, se puede volver a cualquier minuto de la última semana.

## Copia fuera del servidor

Con estas variables en `.env`, `backup.sh` sube a un bucket S3 compatible las copias, el WAL y los adjuntos, y `backup.sh --sync` sube solo lo nuevo:

```dotenv
BACKUP_S3_BUCKET=omni-copias
BACKUP_S3_ENDPOINT=https://s3.us-west-004.backblazeb2.com   # vacío para AWS
BACKUP_S3_REGION=us-west-004
BACKUP_S3_ACCESS_KEY=...
BACKUP_S3_SECRET_KEY=...
```

- Sirve cualquier S3 compatible: Backblaze B2, Cloudflare R2, AWS S3 o un MinIO en otra máquina.
- Usa una clave que solo pueda escribir en ese bucket, no la de tu cuenta.
- Activa el **versionado** o el **bloqueo de objetos** del bucket: así, si alguien entra al servidor y borra las copias, la copia externa conserva las versiones anteriores.
- En el bucket queda `omni/backups/` (copias y adjuntos) y `omni/walarchive/`.

## Restaurar a un minuto

```bash
./scripts/restore.sh --at "2026-12-24 16:59"
```

1. Elige la copia base más nueva que terminó antes de ese momento y comprueba su suma.
2. Pide escribir `restaurar` y para `web`, `api` y `worker`.
3. Archiva el WAL de ahora, para y aparta los datos actuales en `pgdata/antes-<fecha>`.
4. Extrae la copia base, reproduce el WAL hasta ese minuto y arranca todo.

Si Postgres no llega al momento pedido (por ejemplo, porque falta WAL), el script vuelve a poner los datos de antes y lo dice. Los datos apartados ocupan lo mismo que la base: el script dice cómo borrarlos cuando hayas comprobado que todo está bien.

## Restaurar en un servidor nuevo desde el bucket

1. Instala Omni como dice la [guía](README.md) con tu `.env` guardado y arranca con `docker compose up -d`.
2. Baja las copias: `docker compose run --rm --no-deps backup-s3 'export AWS_ACCESS_KEY_ID="$BACKUP_S3_ACCESS_KEY" AWS_SECRET_ACCESS_KEY="$BACKUP_S3_SECRET_KEY" AWS_DEFAULT_REGION="$BACKUP_S3_REGION"; aws ${BACKUP_S3_ENDPOINT:+--endpoint-url $BACKUP_S3_ENDPOINT} s3 sync "s3://$BACKUP_S3_BUCKET/omni/backups" /backups'`.
3. Restaura la copia lógica más nueva: `./scripts/restore.sh backups/omni-<fecha>.dump`.
4. Devuelve los adjuntos al `s3` incluido: `docker compose run --rm --no-deps backup-s3 'aws --endpoint-url "$ATTACHMENTS_ENDPOINT" s3 sync /backups/attachments "s3://$ATTACHMENTS_BUCKET"'`.

Para volver a un minuto en el servidor nuevo, baja también `omni/walarchive/` al volumen `pgdata` (carpeta `walarchive`) antes de `restore.sh --at`.

## Qué no cubre

- **Espacio en disco.** Vigílalo con tu herramienta habitual; una línea de cron sirve: `df -h / | awk 'NR==2 && $5+0 > 85 {print "disco al " $5}'`.
- **Avisos.** Que la copia no se hizo o que el WAL no se archiva lo avisa Omni por correo: [ALERTS.md](ALERTS.md).
