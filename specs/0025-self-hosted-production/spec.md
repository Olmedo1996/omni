# 0025 · Instalación self-hosted de producción: Docker Compose, `omni config check`, copias y actualización

**Estado:** Approved (Diego aprobó las 8 recomendaciones, 2026-12-15) · **Módulo dueño:** platform · **Depende de:** 0002 (y todo lo fusionado hasta 0023) · **Backlog:** 0034 `self-hosted-production` de la [spec 0000](../0000-mvp-scope/spec.md) · **Fecha:** 2026-12-15

## 1. Problema
Omni ya tiene WhatsApp, Telegram, SSO y salud de conexiones (H3 en código), pero **no se puede instalar en un servidor**. El único `docker-compose.yml` es de desarrollo: credenciales de ejemplo, Mailpit, puertos abiertos, el usuario de aplicación de la BD se crea con un script que necesita `psql` o el compose de desarrollo, y el frontend solo lo sirve Vite. La [ADR-0026](../../docs/adr/0026-deployment-saas-and-self-hosted.md) pide un Docker Compose de producción documentado, `omni config check` y un CI que lo levante desde cero; el criterio de aceptación del MVP dice «una instalación nueva con el compose de producción y la guía queda operativa sin pasos no documentados».

Chatwoot resuelve la instalación con un compose de cuatro servicios, pero deja al operador la migración, el proxy con HTTPS, la contraseña de PostgreSQL (vacía en el archivo), la versión (`latest`) y las copias de seguridad ([chatwoot-self-hosting §7](../../docs/research/chatwoot-self-hosting.md#7-garantías-y-fallos)).

## 2. Objetivos / No objetivos
**Objetivos**
- Un directorio `deploy/compose/` con todo lo necesario para instalar Omni en un servidor Linux con Docker: compose, `.env.example`, configuración del proxy y scripts.
- HTTPS automático para un dominio, con el frontend y la API en el mismo origen.
- Versión fija por etiqueta; migración automática y ordenada antes de arrancar API y worker.
- Ningún secreto por defecto: el compose no arranca si falta uno.
- `omni config check`: valida la configuración de todos los roles sin mostrar secretos y, con `--connect`, prueba PostgreSQL, Valkey y SMTP.
- Copia de seguridad y restauración con scripts probados; actualización que hace la copia antes de migrar; vuelta atrás documentada.
- Guía de instalación de principio a fin, incluida una prueba local con `localhost`.
- Un job de CI que levanta el compose de producción desde cero y pasa una prueba de humo.

**No objetivos**
- Desplegar el SaaS, PITR y alertas sobre SLO (backlog 0035).
- Chart de Helm (Fase 5, ADR-0026).
- Almacenamiento S3 de adjuntos: hoy ningún código de Omni escribe en S3. El servicio entra con la spec que suba adjuntos.
- Alta disponibilidad, varias réplicas de PostgreSQL o balanceo entre varias máquinas.
- Telemetría saliente: desactivada (ADR-0026). OpenTelemetry queda como variable opcional.

## 3. Actores, tenant y permisos
- **Operador**: quien instala y mantiene el servidor. Usa la terminal; no hay pantallas nuevas.
- **Primer administrador**: crea la empresa en `/setup` con el código de instalación que el API escribe en sus logs (ya existe, spec 0004), o con `omni tenant create`.
- Self-hosted = una o pocas empresas: `SIGNUP_ENABLED=false` y `TENANT_CREATION_ENABLED=false` por defecto (registro cerrado, como `ENABLE_ACCOUNT_SIGNUP=false` en Chatwoot).
- Sin cambios en permisos ni en tenancy.

## 4. Flujos
### 4.1 Instalar
1. El operador apunta un registro DNS `A`/`AAAA` del dominio al servidor y abre los puertos 80 y 443.
2. Descarga `deploy/compose/` (o clona el repo) y ejecuta `./scripts/init-env.sh`. El script pregunta el dominio, el email para Let's Encrypt y el SMTP, y genera el `.env` con todos los secretos aleatorios (con `omni config secrets` desde la imagen, sin depender de `openssl` en el host). No sobrescribe un `.env` existente.
3. `docker compose run --rm api config check --connect` muestra cada variable como correcta, ausente o inválida (sin valores secretos) y prueba las conexiones.
4. `docker compose up -d`. El orden lo fija `depends_on`:
   `postgres` y `valkey` sanos → `migrate` (aplica migraciones y asegura el usuario de aplicación) termina bien → `api` y `worker` → `web` (proxy) cuando `api` está sano.
5. `docker compose logs api | grep setup_code` da el código; el operador abre `https://<dominio>/setup` y crea la empresa y su administrador.

### 4.2 Copia de seguridad y restauración
- `./scripts/backup.sh`: `pg_dump -Fc` de la base desde el contenedor `postgres` a `./backups/omni-<fecha>.dump`, con su suma SHA-256, y borra las copias más viejas que `BACKUP_KEEP` (por defecto 7). La guía da la línea de `cron` diaria.
- La copia **no** incluye el `.env`: ahí están `SECRETS_ENCRYPTION_KEYS` (sin ellas las credenciales de los canales no se pueden descifrar) y `AUTH_SECRET`. La guía y el script avisan de guardarlo aparte y cifrado.
- `./scripts/restore.sh <archivo>`: comprueba la suma, para `api`, `worker` y `web`, recrea la base, ejecuta `pg_restore`, vuelve a ejecutar `migrate` y levanta todo. Pide confirmación escrita (`restaurar`) porque borra los datos actuales.
- Valkey no se copia: solo guarda contadores de límite de uso y presencia, que se reconstruyen solos. River y el realtime viven en PostgreSQL.

### 4.3 Actualizar y volver atrás
- `./scripts/upgrade.sh <versión>`: hace una copia, cambia `OMNI_VERSION` en `.env`, `docker compose pull` y `up -d`. `migrate` corre antes que API y worker. Si `migrate` falla, API y worker siguen sin arrancar con la versión nueva y el script muestra cómo volver.
- Volver atrás: las migraciones son expand/contract (ADR-0026), así que la versión anterior funciona con el esquema de la siguiente. `./scripts/upgrade.sh <versión anterior>` basta; si la nueva hizo un *contract*, se restaura la copia que hizo el script.

### 4.4 Prueba local sin servidor
`DOMAIN=localhost` hace que el proxy use un certificado propio (`tls internal`): `https://localhost` funciona con un aviso del navegador. SMTP puede apuntar a un Mailpit opcional (perfil `mail-test`) para ver los emails. `make prod-local-up` / `prod-local-down` lo envuelven.

## 5. Reglas de negocio e invariantes
- **Sin secretos por defecto**: cada secreto usa `${VAR:?mensaje}` en el compose; si falta, `docker compose` no arranca y dice cuál.
- **Versión fija**: `OMNI_VERSION` es obligatoria y no admite `latest` (`config check` lo rechaza).
- **Dos usuarios de BD** (spec 0002): `migrate` usa el dueño de las tablas; `api` y `worker` usan el usuario de aplicación, sin poder de dueño, así la RLS se les aplica.
- **Solo el proxy publica puertos** (80, 443 TCP y 443 UDP). PostgreSQL y Valkey quedan en una red interna (`internal: true`) sin salida a Internet; `api` y `worker` están en esa red y en otra con salida (WhatsApp, Telegram, SMTP, OIDC).
- **IP real del cliente**: la red del proxy tiene una subred fija y `TRUSTED_PROXIES` la incluye, así el límite por IP cuenta al cliente y no al proxy.
- **Mismo origen**: `APP_PUBLIC_URL=https://<dominio>`; el proxy sirve el frontend y envía `/api` (con WebSocket), `/webhooks`, `/healthz` y `/readyz` al API. `PUBLIC_BASE_URL` queda vacío (los webhooks cuelgan del mismo dominio).
- **Logs**: rotación en todos los servicios (`json-file`, 10 MB × 5). Los logs siguen sin contenido de mensajes ni secretos.
- **Registro cerrado** y simulador desactivado por defecto en producción.

## 6. Concurrencia e idempotencia
- `migrate` es idempotente (goose) y el usuario de aplicación se asegura con el mismo SQL idempotente que `scripts/db/create-app-user.sh`. Dos `up` a la vez: goose toma su bloqueo en PostgreSQL; el segundo espera y no aplica nada.
- `init-env.sh` no sobrescribe un `.env`; `backup.sh` escribe a un archivo temporal y lo renombra al terminar, así nunca queda una copia a medias con el nombre final.
- `upgrade.sh` se niega a correr si ya hay otro en marcha (archivo de bloqueo con `flock`).

## 7. Contratos
**CLI (binario `omni`)**
- `omni config check [--connect]`: valida las variables de los roles `api`, `worker` y `migrate`. Salida: una línea por variable con `ok`, `falta` o `inválida: <motivo>`, nunca su valor. `--connect` prueba PostgreSQL con los dos usuarios, Valkey (`PING`) y SMTP (conexión y `EHLO`, sin enviar). Código de salida 0 si todo está bien, 1 si no.
- `omni config secrets`: imprime líneas `CLAVE=valor` con secretos nuevos y aleatorios (`AUTH_SECRET`, `RATE_LIMIT_KEY`, `SECRETS_ENCRYPTION_KEYS`, `POSTGRES_PASSWORD`, `APP_DB_PASSWORD`, `VALKEY_PASSWORD`). No lee ni escribe archivos.
- `omni healthcheck [--url http://127.0.0.1:8080/readyz]`: sale con 0 si el API responde 200. La imagen distroless no tiene `curl`, así el `healthcheck` del compose usa el propio binario.
- `omni migrate up`: además, si `APP_DB_PASSWORD` está definida, asegura el usuario de aplicación (`APP_DB_USER`, por defecto `omni_api`) tras migrar.
- Sin cambios en la API HTTP ni en OpenAPI.

**Imágenes**
- `ghcr.io/olmedo1996/omni:<versión>`: el backend actual (sin cambios en el `Dockerfile` salvo la etiqueta OCI de versión).
- `ghcr.io/olmedo1996/omni-web:<versión>`: nuevo `web/Dockerfile`, compila el dashboard y lo sirve con Caddy junto con el `Caddyfile`.
- Se publican desde GitHub Actions al crear una etiqueta `v*`, para `linux/amd64` y `linux/arm64`. El compose también admite construirlas en el servidor (`docker-compose.build.yml`).

**Variables nuevas** (solo del compose): `DOMAIN`, `ACME_EMAIL`, `OMNI_VERSION`, `VALKEY_PASSWORD`, `BACKUP_KEEP`.

## 8. Datos
- Sin migraciones ni tablas nuevas.
- Volúmenes: `pgdata`, `valkeydata`, `caddy_data` (certificados) y `caddy_config`. La guía explica que borrar `caddy_data` obliga a pedir certificados de nuevo (Let's Encrypt limita cuántos por semana).

## 9. UX
- Sin pantallas nuevas. La experiencia es la terminal y la guía `docs/guides/self-hosting/README.md`: requisitos (Linux, 2 vCPU, 4 GB, Docker 24+ con Compose v2, dominio, SMTP), instalación paso a paso, primer administrador, canales (las URLs de webhook ya usan el dominio), copias, restauración, actualización, vuelta atrás, problemas frecuentes y referencia de variables.
- El proxy sirve el frontend con `index.html` sin caché y los archivos con hash con caché larga, compresión y cabeceras de seguridad (HSTS, `X-Content-Type-Options`, `Referrer-Policy`, `frame-ancestors 'none'`).

## 10. Observabilidad y auditoría
- `healthcheck` en `postgres`, `valkey`, `api` y `web`; `docker compose ps` muestra el estado.
- `worker` no tiene HTTP: Docker lo reinicia si termina (`restart: unless-stopped`). Su salud ya se ve en las métricas de colas (spec 0002).
- OpenTelemetry opcional con `OTEL_EXPORTER_OTLP_ENDPOINT`; vacío por defecto.
- Los scripts escriben qué hicieron y dónde dejaron cada copia; nunca imprimen secretos.

## 11. Tests
- Unitarios: `config check` (cada variable ausente o inválida, sin filtrar valores secretos en la salida), `config secrets` (longitudes y formato, `SECRETS_ENCRYPTION_KEYS` válido para `credcrypt`), `healthcheck`.
- Integración (Testcontainers): `migrate up` con `APP_DB_PASSWORD` crea el usuario, es idempotente y no convierte en usuario de aplicación a un rol con más poder.
- `shellcheck` sobre los scripts en `make check`.
- CI `prod-compose-smoke`: construye las dos imágenes, genera un `.env` de prueba con `DOMAIN=localhost`, `up -d --wait`, y comprueba por HTTPS (certificado interno): `/healthz`, que `/setup` crea la empresa con el código de los logs, login, una conversación con el simulador activado solo para la prueba, el WebSocket de realtime a través del proxy, `backup.sh` + `restore.sh` dejan los datos iguales y un segundo `up` no cambia nada.

## 12. Criterios de aceptación
- [ ] Dado un servidor con Docker y un dominio, cuando el operador sigue la guía, entonces Omni queda en `https://<dominio>` con certificado válido sin pasos fuera de la guía.
- [ ] Dado un `.env` sin `POSTGRES_PASSWORD` (o cualquier secreto), cuando ejecuta `docker compose up`, entonces no arranca nada y el error nombra la variable.
- [ ] Dado `OMNI_VERSION=latest`, entonces `config check` falla y explica por qué.
- [ ] Dada una versión nueva con migraciones, cuando ejecuta `upgrade.sh`, entonces hay una copia nueva, `migrate` corre antes que API y worker y nadie atiende con el esquema viejo.
- [ ] Dada una copia de `backup.sh`, cuando ejecuta `restore.sh` en una instalación vacía con el mismo `.env`, entonces vuelven las empresas, conversaciones y canales, y las credenciales de los canales se descifran.
- [ ] Dado un mensaje de Telegram real a una bandeja, entonces llega por `https://<dominio>/webhooks/...` y la bandeja lo muestra en tiempo real.
- [ ] Desde fuera del servidor solo responden los puertos 80 y 443.
- [ ] `make check` y el job `prod-compose-smoke` pasan.

## 13. Rollout
- Docs y scripts nuevos; el binario solo gana subcomandos. Nada cambia en desarrollo.
- Nueva ADR para Caddy como proxy incluido (CLAUDE.md: «No añadas infraestructura … sin una ADR»).
- La publicación de imágenes empieza con la primera etiqueta `v*` (§15, pregunta 8).

## 14. Clarificaciones
- **Sin producción real todavía** (Diego, 2026-12-15): esta spec deja el compose listo y probado (en CI y en local con `localhost`); el despliegue del SaaS sigue en el backlog 0035.
- **Por qué ahora** (Diego, 2026-12-15): elegido antes de 0024 (respuestas predefinidas y macros) para que la beta pueda instalarse cuando haga falta.

## 15. Preguntas abiertas
Resueltas: Diego aprobó las 8 recomendaciones (2026-12-15). Se dejan con su recomendación como registro.

1. **Proxy y HTTPS.** ¿Incluimos el proxy con HTTPS automático en el compose, o lo dejamos al operador como Chatwoot (nginx + certbot en el host)?
   **Recomiendo** incluir **Caddy** (Apache-2.0): pide y renueva el certificado solo, sirve el frontend y pasa el WebSocket sin configuración extra. Con un perfil se puede quitar para quien ya tenga su proxy, y la guía trae el bloque equivalente para nginx.
2. **Imágenes.** ¿Publicamos imágenes en GitHub Container Registry, o se construyen en el servidor?
   **Recomiendo** publicarlas en GHCR al crear una etiqueta `v*` (gratis con el repo público), para amd64 y arm64. Construir en el servidor queda como alternativa documentada; es lento y necesita más memoria.
3. **Migraciones.** ¿Automáticas antes de arrancar, o a mano como en Chatwoot?
   **Recomiendo** automáticas: un servicio `migrate` que termina antes de que arranquen API y worker. Evita el fallo típico de Chatwoot (imagen nueva contra esquema viejo).
4. **Usuario de aplicación de la BD.** ¿Lo crea `omni migrate up`, o un comando aparte?
   **Recomiendo** que lo asegure `omni migrate up` cuando `APP_DB_PASSWORD` está definida. Así basta un servicio y la imagen sin shell no necesita `psql`.
5. **Copias de seguridad.** ¿Script con `pg_dump` y `cron`, o un contenedor que las programe solo?
   **Recomiendo** el script (`backup.sh` + `restore.sh`, probados en CI) con la línea de `cron` en la guía: menos piezas y se entiende qué hace. La copia fuera del servidor (S3) llega cuando exista el almacenamiento S3.
6. **Primera empresa.** ¿Por la web (`/setup` con el código de los logs) o por terminal (`omni tenant create`)?
   **Recomiendo** la web como camino principal, porque ya existe y es lo más sencillo; la terminal queda documentada como alternativa.
7. **CI del compose.** ¿Cuándo corre la prueba de humo?
   **Recomiendo** en los PR que tocan `deploy/`, los `Dockerfile`, `migrations/` o `cmd/`, y una vez por semana. Tarda unos minutos y con el repo público no cuesta.
8. **Primera versión.** Para publicar imágenes hace falta una etiqueta. ¿Cuál y cuándo?
   **Recomiendo** `v0.1.0-beta.1` cuando se fusione la implementación de esta spec. Crear la etiqueta publica las imágenes, así que la creo solo con tu sí.

## 16. Notas de implementación
- **Quitar Caddy (pregunta 1):** en vez de un perfil, `docker-compose.own-proxy.yml` deja a Caddy sin HTTPS en `127.0.0.1:8081` detrás del proxy del operador. Así se conservan el ruteo, las cabeceras y la caché de los archivos, y el proxy propio solo pasa todo el tráfico (la guía trae el bloque de nginx).
- **Primera empresa por terminal (pregunta 6):** `omni tenant create` necesita un usuario que ya exista, así que en una instalación vacía el camino es `/setup`. La guía documenta la terminal para empresas adicionales.
- **Imágenes:** la compilación corre en la plataforma de la máquina y compila para la de destino, así que la imagen arm64 no necesita emulación. El dashboard se sirve desde `omni-web` (Caddy con los archivos en `/srv`); el Caddyfile no va en la imagen, se monta desde `deploy/compose/`.
- **Archivos del dashboard:** `/assets/*` que no existe da 404 (nunca `index.html`), y solo los que existen se guardan un año.
- **Prueba de humo:** `scripts/prod-local.sh smoke`, la misma en local y en `.github/workflows/prod-compose.yml`: HTTPS, `/setup` con el código del log, login, empresa activa, WebSocket por Caddy (y 403 desde otro origen), email en Mailpit, copia, restauración en una instalación vacía (`down -v`) y login otra vez.
- **Valores de `.env`:** los scripts no cargan `.env` con `source` (un remitente como `Omni <a@b.c>` rompería el shell); lo leen con `awk` y escriben entre comillas simples los valores con espacios o símbolos, que Docker Compose lee sin sustituir `$`.
