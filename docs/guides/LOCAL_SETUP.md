# Guía de instalación local

> Objetivo: pasar de "no tengo nada" a "Claude Code trabajando en el repo con la infraestructura levantada" en unos 30–45 minutos. Todo se instala con scripts del repo; esta guía explica qué hace cada paso y qué hacer si falla.

## 0. Requisitos

| Necesitas | Por qué | Lo instala |
|---|---|---|
| macOS 13+, Ubuntu/Debian 22.04+ o Windows 11 con **WSL2** | Los scripts son bash | — |
| 16 GB de RAM recomendados (8 GB mínimo) | Docker + Go + Node + navegador | — |
| ~10 GB libres | Imágenes Docker, toolchains, Chatwoot de referencia (~320 MB) | — |
| git, gh, jq, curl | Control de versiones, PRs, hooks de Claude | `scripts/setup/*` |
| Docker (OrbStack en macOS, Docker Desktop en Windows, Docker Engine en Linux) | PostgreSQL, Valkey, S3, Mailpit | `scripts/setup/*` |
| mise | Fija versiones exactas de Go, Node, pnpm, sqlc, goose… (`mise.toml`) | `scripts/setup/*` |
| Claude Code | El agente | `scripts/setup/*` |
| Cuenta de Claude (Pro/Max o API) | Para iniciar sesión en Claude Code | — |

> **Windows:** trabaja siempre dentro de WSL, con el repo en `~/code/omni` (sistema de archivos de Linux), nunca en `C:\` o `/mnt/c/`: es varias veces más rápido y los hooks/scripts funcionan sin problemas.

## 1. Clonar

```bash
mkdir -p ~/code && cd ~/code
git clone https://github.com/Olmedo1996/omni.git
cd omni
```

Estructura recomendada de carpetas (la referencia de Chatwoot va **al lado**, no dentro):

```text
~/code/
├── omni/        ← este repo
└── chatwoot/    ← referencia de solo lectura (paso 6, opcional)
```

## 2. Sistema base (una vez por máquina)

| Sistema | Comando |
|---|---|
| macOS | `bash scripts/setup/macos.sh` |
| Ubuntu/Debian/WSL2 | `bash scripts/setup/linux.sh` |
| Arch/Omarchy u otras | `linux.sh` usa `apt` y no aplica: instala con tu gestor git, gh, jq, curl, gcc, make, unzip, docker (y grupo `docker`), mise y Claude Code, y sigue en el paso 3 |
| Windows (antes que nada, PowerShell como administrador) | `powershell -ExecutionPolicy Bypass -File scripts\setup\windows.ps1` y después, dentro de Ubuntu (WSL), el paso 1 y `linux.sh` |

Al terminar **abre una terminal nueva** (para que se active mise) y, recomendado: `gh auth login`.

## 3. Herramientas del proyecto, `.env` y hooks

```bash
make bootstrap     # = bash scripts/bootstrap.sh (idempotente)
```

Hace: `mise install` (Go, Node, pnpm, sqlc, goose, golangci-lint, oapi-codegen, govulncheck, gitleaks…), crea `.env` desde `.env.example` con secretos aleatorios de desarrollo, crea `CLAUDE.local.md` (tus notas privadas para Claude), da permisos a los hooks y activa `.githooks/` (escaneo de secretos antes de cada commit).

Después de cada `git pull` vuelve a ejecutarlo: añade a tu `.env` las variables nuevas que aparezcan en `.env.example` sin tocar las tuyas, e instala las versiones nuevas de `mise.toml`.

## 4. Comprobar

```bash
make doctor
```

Debe terminar con `0 errores`. Los avisos (`!`) son opcionales. Si un puerto está ocupado (p. ej. tienes otro PostgreSQL en 5432), cambia `POSTGRES_PORT` y `DATABASE_URL` en `.env`.

## 5. Infraestructura local

```bash
make infra-up        # PostgreSQL 18 + pgvector, Valkey, S3 (RustFS) + bucket, Mailpit
make infra-ps        # estado
make db-shell        # psql
make infra-up-obs    # opcional: + Grafana LGTM (trazas, logs, métricas)
make infra-stop      # parar conservando datos
```

| Servicio | URL |
|---|---|
| PostgreSQL (dueño, migraciones) | `postgres://omni:omni@localhost:5432/omni` |
| PostgreSQL (aplicación) | `postgres://omni_api:omni_api@localhost:5432/omni` (lo crea `make db-app-user`) |
| Valkey | `redis://localhost:6379` |
| S3 API / consola | http://localhost:9000 · http://localhost:9001/rustfs/console/ (`omni` / `omni-dev-secret`) |
| Mailpit | http://localhost:8025 |
| Grafana | http://localhost:3000 |

Para borrar los datos y empezar de cero: `docker compose down -v` (pide confirmación a Claude; es destructivo).

## 5b. Arrancar la aplicación

```bash
make dev             # infra + migraciones + usuario de BD de la app + `omni all` (API en :8080) + Vite en :5173
```

**Dos usuarios de base de datos (desde la spec 0002).** La aplicación se conecta con `omni_api`
(`DATABASE_URL`), que no es dueño de ninguna tabla: así la RLS (reglas de PostgreSQL que filtran filas
por empresa) se le aplica siempre. Las migraciones usan el dueño `omni` (`MIGRATION_DATABASE_URL`).
`make dev` crea `omni_api` con `make db-app-user` (idempotente) después de migrar.

Si tu `.env` es anterior a la spec 0002, cámbialo así (o cópialo de nuevo desde `.env.example`):

```bash
APP_DB_USER=omni_api
APP_DB_PASSWORD=omni_api
DATABASE_URL=postgres://omni_api:omni_api@localhost:5432/omni?sslmode=disable
MIGRATION_DATABASE_URL=postgres://omni:omni@localhost:5432/omni?sslmode=disable
```

y ejecuta `make migrate && make db-app-user` una vez (vale con el volumen de datos que ya tienes).

Abre http://localhost:5173: te lleva a **/login** (desde la spec 0003 todo está detrás del login).
Entra con el usuario de desarrollo **`dev@omni.local`** y la contraseña de `DEV_USER_PASSWORD`
(`omni-dev-password` por defecto); debe decir **"Hola, Dev"**. Ese usuario solo existe con
`APP_ENV=development` (lo fija tu `.env`); sin `APP_ENV` el backend se comporta como producción. En
desarrollo la API escucha solo en `127.0.0.1` (variable `API_HOST`). `make dev` lee `.env` a través de
mise: si no usas `mise activate`, ejecútalo como `mise exec -- make dev`.

**Correos (registro, confirmación, recuperar contraseña).** En desarrollo salen por SMTP a Mailpit:
ábrelo en http://localhost:8025 y pulsa el enlace del correo. Los envía el worker de River, así que
hace falta `omni all` (lo que arranca `make dev`) o `omni worker` además de `omni api`.

Variables nuevas de la spec 0003 (todas en `.env.example`; en producción las marcadas con * son obligatorias):

| Variable | Para qué | Desarrollo |
|---|---|---|
| `APP_PUBLIC_URL`* | Origen del dashboard: enlaces de los correos y comprobación de `Origin` (CSRF). En producción debe ser `https` | `http://localhost:5173` |
| `AUTH_SECRET`* | Clave HMAC del token CSRF (32+ caracteres; genera una con `openssl rand -base64 48`) | Fija de desarrollo |
| `SECRETS_ENCRYPTION_KEYS`* | Claves que cifran las credenciales de los canales (`id:base64,id:base64`, 32 bytes cada una; la primera cifra y todas descifran; genera una con `echo "1:$(openssl rand -base64 32)"`). En producción se rechaza la clave de desarrollo (ADR-0040) | Fija pública de desarrollo |
| `SIGNUP_ENABLED` | Registro público abierto | `false` si no se define; `.env.example` lo pone a `true` |
| `AUTH_HASH_CONCURRENCY` | Hashes Argon2id simultáneos por proceso (≈19 MiB cada uno) | `4` |
| `DEV_USER_PASSWORD` | Contraseña de `dev@omni.local` (solo desarrollo) | `omni-dev-password` |
| `SMTP_HOST`*, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`*, `SMTP_TLS` | Correo saliente (`SMTP_TLS`: `none`, `starttls` o `tls`) | Mailpit en `localhost:1025`, `none` |

**Empresas (spec 0004).** En desarrollo, `dev@omni.local` es admin de **"Empresa demo"** (se crea
sola al arrancar). Las invitaciones salen también por Mailpit; el enlace lleva a `/invite`.

**Instalación propia sin empresas.** Fuera de desarrollo, si no existe ninguna empresa, la API escribe
al arrancar un aviso `installation not configured` con `setup_url` y `setup_code`. Abre esa URL
(`APP_PUBLIC_URL/setup`) y escribe el código para crear el primer admin y su empresa; después
`/setup` se cierra. El código sale de `AUTH_SECRET`: si cambias el secreto, cambia el código (con `APP_ENV=test` y sin `AUTH_SECRET` cada proceso genera su secreto, así que cada réplica tendría un código distinto).
Alternativa por línea de comandos, para un usuario que ya existe (solo necesita `DATABASE_URL`):
`go run ./cmd/omni tenant create --name "Acme" --admin-email ana@example.com [--locale en] [--time-zone Europe/Madrid]`.

| Variable | Para qué | Desarrollo |
|---|---|---|
| `TENANT_CREATION_ENABLED` | Quien tiene sesión puede crear empresas (`POST /api/v1/tenants`) | Igual que `SIGNUP_ENABLED` si no se define |
| `SIMULATOR_ENABLED` | Registra el canal `simulator` (spec 0009) | `true` salvo con `APP_ENV=production` |
| `HEALTH_CHECKS_ENABLED` | Comprobación periódica de la salud de las conexiones y sus avisos (spec 0023) | `true` |

Si tu `.env` es anterior a la spec 0003, copia esas líneas desde `.env.example`. `SMTP_FROM` va entre
comillas porque lleva `<` y `>` (los scripts de `scripts/db/` leen `.env` con bash).

| Comando | Qué hace |
|---|---|
| `go run ./cmd/omni migrate up` · `make migrate` | Aplica las migraciones pendientes (usuario dueño, `MIGRATION_DATABASE_URL`) |
| `make db-app-user` | Crea o actualiza el usuario de BD de la aplicación (`omni_api`, miembro de `omni_app`). Las variables del entorno ganan a `.env`; se niega a usar un rol superusuario o dueño de tablas |
| `go run ./cmd/omni migrate status` | Lista las migraciones y su estado |
| `go run ./cmd/omni api` | Solo la API (nunca migra) |
| `go run ./cmd/omni tenant create --name … --admin-email …` | Crea una empresa con un usuario existente como admin y cierra `/setup` |
| `go run ./cmd/omni worker` | Solo los jobs en segundo plano (River), sin HTTP. `omni all` hace API + jobs en un proceso |
| `make app-up` · `make app-down` | Backend en Docker (`omni-migrate`, `make db-app-user` y después `omni` y `omni-worker`, perfil `app`), publicado solo en `127.0.0.1:8080` |
| `curl localhost:8080/healthz` · `curl localhost:8080/readyz` | Vivo · listo (BD disponible) |
| `make e2e` | E2E completo, igual que el CI: levanta la infra, compila y arranca el backend con los proveedores falsos (Meta, Telegram y el proveedor OIDC), corre Playwright y lo apaga todo. Para `make dev` antes, porque usa el puerto 8080. La primera vez: `pnpm -C web/apps/dashboard exec playwright install chromium`. Un solo spec: `make e2e ARGS="e2e/whatsapp.spec.ts"` |

## 6. Referencia de Chatwoot (opcional, recomendado)

```bash
make chatwoot-ref    # clona la última versión estable en ../chatwoot (~320 MB, clon superficial)
```

El script registra la carpeta en tu `.claude/settings.local.json` (no se sube a git) como directorio adicional **de solo lectura** y define `CHATWOOT_REF_DIR`. Así Claude puede leer el código de Chatwoot con la skill `/chatwoot-ref` sin poder modificarlo. Por qué fuera del repo y cómo usarlo: [CHATWOOT_REFERENCE.md](CHATWOOT_REFERENCE.md).

## 7. Claude Code

```bash
claude               # siempre desde la raíz del repo
```

La primera vez:
1. `/login` con tu cuenta.
2. Acepta **confiar en la carpeta** y los servidores MCP de `.mcp.json` (Context7 para documentación de librerías y Playwright para el navegador).
3. `/output-style` → *Learning* mientras aprendes Go.
4. Opcional: skills de Matt Pocock (interrogatorio, glosario, TDD), que usan `/iniciar-spec` e `/iniciar-impl` si están: `claude plugin install mattpocock-skills@claude-plugins-official`.
5. Comprueba que carga la configuración: `/skills` (o escribe `/` y verás `iniciar-spec`, `iniciar-impl`, `spec`, `clarify`, `plan-feature`, `analyze`, `implement-task`, `verify`, `adr`, `new-module`, `new-channel`, `db-migration`, `concurrency-test`, `chatwoot-ref`) y `/agents` (architect, researcher, go-backend, frontend, reviewer).

Qué hay configurado y por qué: [docs/plan/05_GUIA_CLAUDE_CODE.md](../plan/05_GUIA_CLAUDE_CODE.md).

## 8. Canales de mensajería (cuando llegues a la Fase 3)

Ningún canal real está activo por defecto. En desarrollo se usa el **simulador** (sin cuentas). Cuando toque:

- Telegram (gratis, 10 minutos): [channels/TELEGRAM.md](channels/TELEGRAM.md)
- WhatsApp Cloud API de Meta: [channels/WHATSAPP_CLOUD_API.md](channels/WHATSAPP_CLOUD_API.md)
- Salud de las conexiones (comprobaciones, avisos, cambiar la URL del webhook): [channels/HEALTH.md](channels/HEALTH.md)
- Webhooks hacia tu máquina: `make tunnel` (URL pública temporal con Cloudflare Tunnel) → copiar a `PUBLIC_BASE_URL` en `.env`.

### Inicio de sesión por empresa (SSO)

Para probarlo sin cuentas: `make sso-fake` y `OIDC_ALLOW_PRIVATE_NETWORK=true` en `.env`. Pasos y guías por proveedor (Google Workspace, Microsoft Entra ID, Keycloak, Okta, Active Directory): [sso/README.md](sso/README.md).

### Probar la instalación de producción

`make prod-local-up` levanta el Docker Compose de producción (Caddy con HTTPS, imágenes construidas desde tu clon) en `https://localhost:8443`, sin tocar tu entorno de desarrollo. Para instalarlo en un servidor: [self-hosting/README.md](self-hosting/README.md).

## 9. Flujo diario

```bash
git switch main && git pull
make bootstrap        # solo si cambió mise.toml o .env.example
make infra-up
git switch -c feat/<modulo>-<desc>
claude                # /iniciar-spec <idea>  →  /iniciar-impl NNNN
```

## Problemas frecuentes

| Síntoma | Solución |
|---|---|
| `mise: command not found` tras el setup | Abre una terminal nueva o `source ~/.bashrc` / `~/.zshrc` |
| `go`/`node` con versión distinta a `mise.toml` | `mise install` y comprueba `mise ls`; revisa que `mise activate` está en tu shell |
| `docker: permission denied` (Linux) | Cierra sesión y vuelve a entrar (el setup te añadió al grupo `docker`) |
| Docker no responde en WSL | Docker Desktop → Settings → Resources → WSL integration → activa tu distro |
| Puerto ocupado | Cambia `*_PORT` en `.env` (y `DATABASE_URL` si es PostgreSQL) |
| Claude no ve las skills | Ejecútalo desde la raíz del repo; `/skills` para listarlas |
| Claude no puede leer `../chatwoot` | Reinicia Claude tras `make chatwoot-ref`; revisa `.claude/settings.local.json` |
| `make check` falla en "el código generado no está al día" | Ejecuta `make gen` y haz commit de lo generado (también falla si lo generado está sin commit) |
| `config: MIGRATION_DATABASE_URL is required` o `password authentication failed for user "omni_api"` | `.env` anterior a la spec 0002: ver §5b (dos usuarios de BD) y ejecuta `make db-app-user` |
| `/api/v1/me` responde 401 en local | Falta `APP_ENV=development` en `.env`, o el proceso no lo lee (usa `mise exec -- …`) |

### Tests de integración sin Docker
`OMNI_TEST_PG_URL=postgres://<superusuario>@127.0.0.1:5433/postgres?sslmode=disable go test -tags=integration ./...` usa un PostgreSQL ya en marcha (cada test crea y borra su base). Los tests que necesitan Valkey o Mailpit siguen requiriendo Docker. CI no lo usa: sigue con Testcontainers.
