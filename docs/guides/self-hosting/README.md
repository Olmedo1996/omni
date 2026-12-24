# Instalar Omni en tu servidor (self-hosted)

Esta guía deja Omni funcionando en `https://<tu-dominio>` con Docker Compose: PostgreSQL, Valkey, la API, el worker y Caddy con HTTPS automático. Todo lo que hace falta está en [`deploy/compose/`](../../../deploy/compose/). La decisión de diseño está en la [spec 0025](../../../specs/0025-self-hosted-production/spec.md) y en la [ADR-0043](../../adr/0043-caddy-production-proxy.md).

Si solo quieres verlo funcionar en tu máquina, salta a [Probar en local](#probar-en-local).

## 1. Requisitos

- Un servidor Linux de 64 bits (amd64 o arm64) con **2 vCPU y 4 GB de RAM** como mínimo.
- **Docker 24 o más nuevo con Compose v2** (`docker compose version` debe responder).
- Un **dominio** (por ejemplo `omni.tuempresa.com`) con un registro DNS `A` (y `AAAA` si usas IPv6) que apunte al servidor.
- Un **segundo nombre para el chat web** de tu sitio, por defecto `widget.<dominio>` (`widget.omni.tuempresa.com`), con otro registro DNS al mismo servidor. Va aparte para que una página ajena con el chat nunca comparta origen con el dashboard. Si no vas a usar el chat web, Caddy solo deja un aviso en el log al no poder pedir su certificado.
- Los puertos **80 y 443** libres y abiertos en el firewall: Caddy los usa para pedir el certificado y servir Omni.
- Un **servidor SMTP** para las invitaciones, recuperar contraseñas y los avisos (el de tu correo de empresa, Amazon SES, Postmark, Brevo...).

## 2. Instalar

```bash
git clone https://github.com/Olmedo1996/omni.git
cd omni/deploy/compose
./scripts/init-env.sh
```

`init-env.sh` pregunta la versión, el dominio, el email para Let's Encrypt y los datos del SMTP, y genera todos los secretos con la propia imagen de Omni. Escribe `deploy/compose/.env`, que solo puede leer tu usuario. Nunca sobrescribe un `.env` que ya exista.

> **Guarda una copia de `.env` fuera del servidor y cifrada** (un gestor de contraseñas sirve). Ahí está `SECRETS_ENCRYPTION_KEYS`: sin esa clave no se pueden descifrar las credenciales de WhatsApp, Telegram y SSO, ni siquiera restaurando una copia de seguridad.

Comprueba la configuración y arranca:

```bash
docker compose run --rm cli config check --connect   # cada línea debe decir ok
docker compose up -d
docker compose ps                                     # todo "healthy"; migrate sale con código 0
```

El servicio `migrate` aplica las migraciones y crea el usuario de aplicación de la base de datos antes de que arranquen `api` y `worker`, así que no hay pasos de base de datos a mano. La primera vez Caddy tarda unos segundos en obtener el certificado.

## 3. Primer administrador y primera empresa

1. Busca el código de instalación en el log de la API:
   ```bash
   docker compose logs api | grep setup_code
   ```
2. Abre `https://<tu-dominio>/setup`, pega el código y crea tu usuario administrador y la empresa.
3. Entra con ese usuario. Desde **Ajustes** invitas al resto del equipo por email.

Otra empresa más para un usuario que ya existe (por ejemplo, para separar dos marcas en la misma instalación), por terminal:

```bash
docker compose run --rm cli tenant create --name "Otra empresa" --admin-email tu@empresa.com
```

El registro abierto (`SIGNUP_ENABLED`) y la creación de empresas por cualquiera (`TENANT_CREATION_ENABLED`) vienen apagados: en una instalación de empresa la gente entra por invitación o por SSO.

## 4. Canales

Las URLs de webhook que muestra Omni al conectar un canal ya usan tu dominio (`https://<tu-dominio>/webhooks/...`), así que no hace falta un túnel como en desarrollo.

- **WhatsApp Cloud API:** [guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md), desde el paso 1 (el paso 0 es solo para desarrollo).
- **Telegram:** [guía de Telegram](../channels/TELEGRAM.md). Deja `TELEGRAM_API_BASE_URL` sin definir.
- **Correo (Gmail, Outlook, tu propio servidor):** [guía de correo](../email/README.md), desde el paso 1. Si tu servidor de correo está en tu red interna, pon `EMAIL_ALLOW_PRIVATE_NETWORK=true`.
- **SSO (Google, Microsoft, Keycloak, Active Directory):** [guía de SSO](../sso/README.md).
- **Chat web para tu sitio:** [guía del chat web](../webchat/README.md). El código para pegar ya usa `https://<WIDGET_DOMAIN>`.
- **Archivos, imágenes y ubicaciones:** [guía de adjuntos](../attachments/README.md). Se guardan en el servicio `s3` incluido (volumen `s3data`), o en tu propio S3 si cambias las variables `S3_*`.

Para apagar un canal en toda la instalación, pon `TELEGRAM_ENABLED`, `WHATSAPP_ENABLED`, `EMAIL_ENABLED` o `SSO_ENABLED` en `false` en `.env` y ejecuta `docker compose up -d`.

## 5. Copias de seguridad

```bash
./scripts/backup.sh
```

Hace tres cosas y conserva las `BACKUP_KEEP` más nuevas de cada una (7 por defecto):

- `backups/omni-<fecha>.dump`: la base entera (`pg_dump -Fc`), para restaurarla o moverla a otro servidor.
- `backups/base-<fecha>.tar.gz`: una copia base. Junto con el WAL que Postgres archiva cada minuto, permite volver a **cualquier minuto** de los últimos `BACKUP_KEEP` días (paso 6).
- `backups/attachments/`: los adjuntos del servicio `s3` incluido, archivo por archivo. Si usas tu propio S3 (AWS, R2, B2), sus copias son las de tu proveedor.

Para una copia diaria a las 03:15, y para subir el WAL nuevo cada 15 minutos si configuraste la copia externa, añade con `crontab -e`:

```cron
15 3 * * *   /ruta/a/omni/deploy/compose/scripts/backup.sh >> /var/log/omni-backup.log 2>&1
*/15 * * * * /ruta/a/omni/deploy/compose/scripts/backup.sh --sync >> /var/log/omni-backup.log 2>&1
```

Con `OPS_ALERT_EMAIL` en `.env`, Omni te escribe si la copia no se hizo o falló ([ALERTS.md](ALERTS.md)). Una copia que solo vive en el mismo disco no sirve si el disco falla. Con `BACKUP_S3_BUCKET` en `.env` (y su endpoint y claves), `backup.sh` sube todo a ese bucket: copias, WAL y adjuntos. Detalles, costos y cómo restaurar desde el bucket: [BACKUPS.md](BACKUPS.md). **La copia no incluye `.env`**; guárdalo aparte, como dice el paso 2.

## 6. Restaurar

A un minuto, por ejemplo justo antes de un borrado por error:

```bash
./scripts/restore.sh --at "2026-12-24 16:59"        # hora del servidor
./scripts/restore.sh --at "2026-12-24 16:59 -03:00" # o con su zona
```

Elige la copia base anterior a ese momento, para `web`, `api` y `worker`, **aparta** los datos actuales (no los borra), reproduce el WAL hasta ese minuto y arranca todo. Al terminar dice cómo borrar los datos apartados cuando estés seguro.

La base entera desde una copia lógica:

```bash
./scripts/restore.sh backups/omni-20261215-031500.dump
```

El script comprueba la suma, pide escribir `restaurar`, para `web`, `api` y `worker`, **borra la base de datos actual**, la recrea desde la copia y vuelve a arrancar todo (las migraciones corren otra vez, así que una copia de una versión anterior queda al día).

Para mover Omni a un servidor nuevo: instala Docker, copia el repositorio, tu `.env` guardado y la copia, ejecuta `docker compose up -d` y luego `restore.sh` con la copia lógica. Los adjuntos se devuelven como dice [BACKUPS.md](BACKUPS.md).

## 7. Actualizar y volver atrás

Las versiones están en [las releases del repositorio](https://github.com/Olmedo1996/omni/releases). Lee las notas antes de actualizar.

```bash
git pull                       # trae el compose y los scripts de la versión nueva
./scripts/upgrade.sh v0.2.0
```

`upgrade.sh` hace una copia de seguridad, cambia `OMNI_VERSION` en `.env`, añade a `.env` los secretos nuevos que pida la versión (por ejemplo `S3_SECRET_KEY`, que llegó con los adjuntos; los que ya tienes no cambian), descarga las imágenes y arranca; `migrate` aplica las migraciones nuevas antes que `api` y `worker`. Si la descarga falla, nada cambia. Si la versión nueva no arranca, el script dice cómo volver:

```bash
./scripts/upgrade.sh v0.1.0-beta.1            # la versión anterior
./scripts/restore.sh backups/omni-<fecha>.dump # solo si la nueva ya cambió datos de forma incompatible
```

`OMNI_VERSION` nunca es `latest`: cada instalación sabe qué versión corre y actualiza cuando decide.

### Construir las imágenes en el servidor

Si no quieres descargar las imágenes de GHCR (por ejemplo, para probar una rama), constrúyelas desde el clon. Necesita unos 4 GB de memoria libres:

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

## 8. Con tu propio proxy

Si el servidor ya tiene nginx, Traefik o un balanceador con HTTPS, Caddy puede quedarse detrás sin pedir certificados, escuchando solo en `127.0.0.1:8081` (cámbialo con `WEB_LOCAL_PORT`):

```bash
docker compose -f docker-compose.yml -f docker-compose.own-proxy.yml up -d
```

Tu proxy pasa todo el tráfico del dominio y del chat web (`WIDGET_DOMAIN`), WebSocket incluido y con la cabecera `Host` intacta: Caddy sabe por ella cuál de los dos sirve. Con nginx:

```nginx
server {
    listen 443 ssl http2;
    server_name omni.tuempresa.com widget.omni.tuempresa.com;
    # ssl_certificate y ssl_certificate_key de tu certificado

    client_max_body_size 25m;

    location / {
        proxy_pass http://127.0.0.1:8081;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header Upgrade $http_upgrade;     # WebSocket de tiempo real
        proxy_set_header Connection $connection_upgrade;
        proxy_read_timeout 1h;
    }
}

# En el bloque http de nginx.conf:
map $http_upgrade $connection_upgrade { default upgrade; '' close; }
```

## 9. Probar en local

Desde la raíz del repositorio, con Docker:

```bash
make prod-local-up                 # construye las imágenes y levanta todo en https://localhost:8443
bash scripts/prod-local.sh smoke   # opcional: la misma prueba de humo que el CI
make prod-local-down               # para todo (conserva los datos)
bash scripts/prod-local.sh reset   # borra datos, imágenes locales y deploy/compose/.env.local
```

Usa `deploy/compose/.env.local` y el proyecto `omni-prod-local`, así no toca tu entorno de desarrollo. El chat web queda en `https://widget.localhost:8443`. El navegador avisará del certificado (lo firma Caddy localmente): acéptalo. Los emails se ven en `http://127.0.0.1:8026`. El código de `/setup` sale con `docker compose -p omni-prod-local logs api | grep setup_code`.

## 10. Problemas frecuentes

| Síntoma | Qué mirar |
|---|---|
| `docker compose up` dice `Falta X en .env` | Falta una variable obligatoria. `./scripts/init-env.sh` las genera todas; si editaste `.env` a mano, compara con `.env.example`. |
| `migrate` sale con error | `docker compose logs migrate`. Con `APP_DB_PASSWORD` de menos de 16 caracteres se niega a crear el usuario. |
| El navegador no abre `https://<dominio>` | `docker compose logs web`: Caddy dice si Let's Encrypt no pudo validar el dominio. Revisa que el DNS apunte al servidor (`dig +short <dominio>`) y que los puertos 80 y 443 estén abiertos. |
| `bind: address already in use` en `web` | Otro programa usa el 80 o el 443 (`sudo ss -ltnp 'sport = :443'`). Páralo, cambia `HTTP_PORT`/`HTTPS_PORT` o usa [tu propio proxy](#8-con-tu-propio-proxy). |
| No llegan los emails | `docker compose run --rm cli config check --connect` prueba la conexión SMTP. Revisa `SMTP_TLS` (`starttls` en 587, `tls` en 465) y el remitente que permite tu proveedor. |
| El tiempo real no se actualiza | Si usas tu propio proxy, faltan las cabeceras `Upgrade` y `Connection` del ejemplo de nginx. |
| El chat web no aparece en tu sitio | Abre `https://<WIDGET_DOMAIN>/widget/sdk.js`: debe responder JavaScript. Si no, revisa el DNS de `WIDGET_DOMAIN` y `docker compose logs web`. Si responde, mira la pestaña **Seguridad** de la bandeja: con sitios en la lista, el chat solo aparece en ellos. |
| `Pool overlaps with other one on this address space` | La red `edge` (`172.31.250.0/24`) choca con otra red del servidor. Cambia `EDGE_SUBNET` en `.env`. |
| `Falta S3_SECRET_KEY en .env` tras un `git pull` | Tu `.env` es anterior a los adjuntos. `./scripts/upgrade.sh <versión>` la genera; o añade a mano `S3_SECRET_KEY=` con un valor de `openssl rand -hex 32`. |
| Subir un archivo dice que el almacenamiento no está disponible | `docker compose ps -a s3 s3-init`: `s3` debe estar en marcha y `s3-init` terminado sin error (`docker compose logs s3-init`). Con tu propio S3, revisa `S3_ENDPOINT`, las claves y que el bucket exista. |
| Alguien perdió el teléfono y los códigos de la verificación en dos pasos | Un admin de su empresa la restablece en **Miembros**. Si pertenece a varias empresas o no hay admin que pueda: `docker compose run --rm cli mfa reset --email persona@empresa.com` (cierra sus sesiones y le avisa por correo). |
| Las credenciales de un canal dejaron de funcionar tras restaurar | El `.env` no es el de la instalación que hizo la copia: `SECRETS_ENCRYPTION_KEYS` tiene que ser el mismo. |

Cada servicio guarda como máximo 50 MB de logs (5 archivos de 10 MB). `docker compose logs -f api worker` los muestra en vivo; los logs nunca incluyen el contenido de los mensajes, tokens ni secretos.

## 11. Referencia de variables

Todas van en `deploy/compose/.env`. Las marcadas con * son obligatorias; `init-env.sh` rellena los secretos.

| Variable | Para qué | Por defecto |
|---|---|---|
| `OMNI_VERSION`* | Versión de las imágenes (`v0.1.0-beta.1`). Nunca `latest` | |
| `OMNI_IMAGE`, `OMNI_WEB_IMAGE` | Imágenes de la API y del dashboard | `ghcr.io/olmedo1996/omni`, `ghcr.io/olmedo1996/omni-web` |
| `DOMAIN`* | Dominio, sin `https://` | |
| `ACME_EMAIL`* | Email para los avisos de Let's Encrypt | |
| `WIDGET_DOMAIN` | Nombre del chat web para tu sitio, sin `https://`. Necesita su propio registro DNS | `widget.<DOMAIN>` |
| `HTTP_PORT`, `HTTPS_PORT` | Puertos publicados por Caddy | `80`, `443` |
| `EDGE_SUBNET` | Red entre Caddy y la API; la API solo confía en `X-Forwarded-For` desde aquí | `172.31.250.0/24` |
| `POSTGRES_PASSWORD`* | Contraseña del dueño de las tablas (solo la usan `migrate` y `cli`) | |
| `APP_DB_PASSWORD`* | Contraseña del usuario de aplicación (la RLS se le aplica). Mínimo 16 caracteres | |
| `VALKEY_PASSWORD`* | Contraseña de Valkey (límites de peticiones y presencia) | |
| `AUTH_SECRET`* | Firma de sesiones y tokens CSRF | |
| `RATE_LIMIT_KEY`* | Clave de los contadores de límites (32 caracteres o más) | |
| `SECRETS_ENCRYPTION_KEYS`* | Claves que cifran las credenciales de los canales (`id:base64`) | |
| `S3_SECRET_KEY`* | Clave del S3 de los adjuntos (la del servicio `s3`, o la de tu proveedor) | |
| `S3_ENDPOINT`, `S3_REGION`, `S3_ACCESS_KEY`, `S3_BUCKET` | Dónde se guardan los adjuntos. Cambia los cuatro para usar AWS, R2 o B2 | `http://s3:9000`, vacío, `omni`, `omni-attachments` |
| `S3_FORCE_PATH_STYLE` | Bucket en la ruta (`true`) o en el nombre del host (`false`, el de AWS) | `true` si hay `S3_ENDPOINT` |
| `S3_PUBLIC_ENDPOINT` | Solo con tu propio S3 público: las descargas van por URL firmada a esta dirección (`https://`) en vez de pasar por la API | vacío |
| `ATTACHMENTS_MAX_MB` | Tamaño máximo de un archivo (1 a 100). WhatsApp y Telegram tienen topes propios | `25` |
| `MAP_TILES_URL` | Mosaicos del mapa de las ubicaciones (`https://...{z}/{x}/{y}...`), u `off` para mostrar solo los enlaces | OpenStreetMap |
| `SMTP_HOST`*, `SMTP_PORT`, `SMTP_TLS`, `SMTP_USERNAME`, `SMTP_PASSWORD` | Servidor de correo saliente | puerto `587`, `starttls` |
| `SMTP_FROM`* | Remitente, por ejemplo `Omni <no-reply@tuempresa.com>` | |
| `TELEGRAM_ENABLED`, `WHATSAPP_ENABLED`, `SSO_ENABLED` | Canales y SSO disponibles en la instalación | `false` (el `.env` de `init-env.sh` los enciende) |
| `EMAIL_ENABLED`, `EMAIL_POLL_INTERVAL`, `EMAIL_ALLOW_PRIVATE_NETWORK` | Canal de correo, cada cuánto se lee cada buzón y si se aceptan servidores en tu red interna | `true`, `60s`, `false` |
| `SIGNUP_ENABLED`, `TENANT_CREATION_ENABLED` | Registro abierto y creación de empresas por cualquiera | `false` |
| `POSTGRES_USER`, `POSTGRES_DB`, `APP_DB_USER` | Nombres de la base de datos y sus usuarios | `omni`, `omni`, `omni_api` |
| `BACKUP_KEEP` | Copias que conserva `backup.sh` (y días de restauración a un minuto) | `7` |
| `OPS_ALERT_EMAIL`, `OPS_ALERT_LOCALE` | Correo que recibe los avisos de la instalación y su idioma ([ALERTS.md](ALERTS.md)) | vacío: sin correos; `es` |
| `BACKUP_S3_BUCKET`, `BACKUP_S3_ENDPOINT`, `BACKUP_S3_REGION`, `BACKUP_S3_ACCESS_KEY`, `BACKUP_S3_SECRET_KEY` | Bucket externo donde `backup.sh` sube las copias, el WAL y los adjuntos ([BACKUPS.md](BACKUPS.md)) | vacío: sin copia externa |
| `LOG_LEVEL` | `debug`, `info`, `warn` o `error` | `info` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Envía trazas y métricas a un colector OpenTelemetry | vacío (no envía) |
| `AUTH_HASH_CONCURRENCY` | Cálculos de contraseña a la vez (memoria) | `4` |
| `WEB_LOCAL_PORT` | Puerto local de Caddy con [tu propio proxy](#8-con-tu-propio-proxy) | `8081` |
| `APP_PUBLIC_URL` | Solo para pruebas con otro puerto (`make prod-local-up`) | `https://<DOMAIN>` |
| `WIDGET_PUBLIC_URL` | Solo para pruebas con otro puerto (`make prod-local-up`) | `https://<WIDGET_DOMAIN>` |
