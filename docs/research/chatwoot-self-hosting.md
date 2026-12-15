# Chatwoot: cómo se instala y se mantiene en producción (self-hosted)

Referencia para la spec [0025](../../specs/0025-self-hosted-production/spec.md). Solo comportamiento, sin copiar código (skill `chatwoot-ref`). Versión estudiada: **v4.20.3**. No se leyó `enterprise/`.

## 1. Qué ofrece
Chatwoot tiene dos caminos de instalación:

1. **Docker Compose** (`docker-compose.production.yaml`): cuatro servicios, `rails` (web), `sidekiq` (jobs), `postgres` y `redis`.
2. **Script para Ubuntu** (`deployment/setup_20.04.sh`, 1448 líneas) que instala todo en la máquina (Ruby, Node, PostgreSQL, Redis, nginx, certbot, unidades systemd) y deja el comando `cwctl` para operar (instalar, actualizar, ver logs, SSL, consola).

## 2. El compose de producción
- Una sola imagen `chatwoot/chatwoot:latest` para web y jobs, con la configuración en un `.env` compartido (`docker-compose.production.yaml:5-8`). La etiqueta `latest` hace que dos `pull` en días distintos instalen versiones distintas.
- Web y jobs son servicios separados con el mismo ancla YAML (`:10-34`), `restart: always`, sin `healthcheck`.
- Todos los puertos se publican solo en `127.0.0.1` (`:16`, `:41`, `:58`): el acceso público va por un proxy del host.
- PostgreSQL con pgvector y la contraseña **vacía** en el archivo, con el comentario «pon la tuya» (`:44-48`). Redis con `--requirepass` desde el `.env` (`:53`).
- El arranque de web espera a PostgreSQL con `pg_isready` en un bucle y luego ejecuta el proceso (`docker/entrypoints/rails.sh:14-19`, `:34`). **No migra**: el compose no tiene un paso de migración.
- Adjuntos en un volumen local `storage_data` por defecto (`ACTIVE_STORAGE_SERVICE=local`, `.env.example:163`), o S3 si se configura.
- `ENABLE_ACCOUNT_SIGNUP=false` por defecto (`.env.example:44`) y `FORCE_SSL` desactivado (`.env.example:38`, `config/environments/production.rb:46`).

## 3. Migraciones
- La tarea `db:chatwoot_prepare` carga el esquema y los datos iniciales si la base está vacía y, si no, ejecuta las migraciones pendientes (`lib/tasks/db_enhancements.rake:15-31`). Tras migrar carga la configuración de instalación (`:2-7`).
- El instalador la ejecuta al instalar (`deployment/setup_20.04.sh:505-508`) y pide hacerlo a mano con Docker (mensaje en `:810`). Si el operador actualiza la imagen y olvida migrar, la app arranca contra un esquema viejo.

## 4. HTTPS y proxy
- nginx en el host, con certbot y Let's Encrypt (`setup_20.04.sh:351-352`, `:627-636`).
- La plantilla (`deployment/nginx_chatwoot.conf:1-60`) redirige 80 → 443, pasa `Upgrade`/`Connection` para WebSocket (`:7-10`, `:44-46`), `X-Forwarded-*` (`:37-42`), `client_max_body_size 0` y un `proxy_read_timeout` de 10 horas (`:48-49`).
- Con Docker, el proxy y el certificado son trabajo del operador.

## 5. Actualizar
- `cwctl --upgrade` (`setup_20.04.sh:1071-1188`): comprueba prerrequisitos (pgvector desde v4, Redis, Node), hace `git pull`, instala dependencias, compila y migra. Avisa de hacer copia de seguridad antes (`:1088`), pero no la hace.
- Con Docker: `pull` de la imagen nueva, migrar a mano y volver a levantar.

## 6. Copias de seguridad
No hay nada incluido: ni tarea, ni script, ni guía de restauración en el repo. El instalador solo lo recomienda antes de actualizar.

## 7. Garantías y fallos
| Tema | Chatwoot | Riesgo |
|---|---|---|
| Versión | `latest` | actualizaciones sin querer, imposible volver atrás con seguridad |
| Migraciones | manuales | app nueva contra esquema viejo |
| Secretos | contraseña de PostgreSQL vacía en el archivo | instalación insegura si se olvida |
| Salud | sin `healthcheck` | Docker no sabe si web está viva |
| Backups | ninguno | pérdida de datos |
| HTTPS | nginx + certbot en el host, a mano con Docker | pasos sin documentar |
| Validación de config | no hay un comando para revisarla antes de arrancar | errores al primer uso |

## 8. Qué tomamos y qué mejoramos (para Omni)
- **Tomamos**: un compose con servicios separados web/jobs, una imagen para los dos, puertos internos, el proxy delante con WebSocket, registro cerrado por defecto.
- **Mejoramos**: versión fija por etiqueta; migración automática y ordenada antes de arrancar web y jobs; secretos obligatorios (no arranca sin ellos); `healthcheck` en todos los servicios; HTTPS automático incluido en el compose; `omni config check` antes de arrancar; script de copia de seguridad y de restauración probado; actualización que hace la copia antes de migrar.
