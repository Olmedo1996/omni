# omni · comandos del proyecto. `make help` para ver todos.
# En Fase 0 todavía no hay código Go ni web: los objetivos que lo necesitan lo detectan y lo avisan.
SHELL := /bin/bash
.DEFAULT_GOAL := help
HAS_GO  := $(wildcard go.mod)
HAS_WEB := $(wildcard web/package.json)
COMPOSE := docker compose

.PHONY: help
help: ## Muestra esta ayuda
	@grep -hE '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

# ---------- Entorno ----------
.PHONY: bootstrap doctor
bootstrap: ## Instala herramientas fijadas (mise), prepara .env, hooks y CLAUDE.local.md
	@bash scripts/bootstrap.sh
doctor: ## Comprueba que el entorno está listo
	@bash scripts/doctor.sh

# ---------- Infraestructura local ----------
.PHONY: infra-up infra-up-obs infra-stop infra-logs infra-ps db-shell db-shell-ro db-app-user
infra-up: ## Levanta PostgreSQL, Valkey, S3 y Mailpit
	$(COMPOSE) up -d --wait postgres valkey mailpit
	$(COMPOSE) up -d s3
	$(COMPOSE) up s3-init
infra-up-obs: infra-up ## Igual que infra-up + Grafana LGTM (http://localhost:3000)
	$(COMPOSE) --profile observability up -d --wait otel-lgtm
infra-stop: ## Para la infraestructura (conserva los datos)
	$(COMPOSE) --profile observability stop
infra-logs: ## Logs de la infraestructura
	$(COMPOSE) logs -f --tail=100
infra-ps: ## Estado de los contenedores
	$(COMPOSE) ps -a
db-app-user: ## Crea o actualiza el usuario de BD de la aplicación (omni_api, miembro de omni_app). Tras migrar
	@bash scripts/db/create-app-user.sh
db-shell: ## psql como usuario dueño de las tablas
	$(COMPOSE) exec postgres psql -U omni -d omni
db-shell-ro: ## psql como usuario de solo lectura (seguro para Claude)
	$(COMPOSE) exec -e PGPASSWORD=omni_ro postgres psql -h localhost -U omni_ro -d omni

# ---------- Canales y referencias ----------
.PHONY: tunnel telegram-fake pay-fake ai-fake email-fake whatsapp-hello whatsapp-fake meta-fake sso-fake chatwoot-ref
TUNNEL_IMAGE ?= cloudflare/cloudflared:latest
tunnel: ## URL pública temporal hacia el backend local (webhooks de Telegram/Meta). Copia la URL a PUBLIC_BASE_URL
	@if command -v cloudflared >/dev/null; then cloudflared tunnel --no-autoupdate --url http://localhost:$${API_PORT:-8080}; \
	else docker run --rm --add-host=host.docker.internal:host-gateway $(TUNNEL_IMAGE) tunnel --no-autoupdate --url http://host.docker.internal:$${API_PORT:-8080}; fi
telegram-fake: ## Telegram falso local para probar el canal sin bot real (cmd/faketelegram, docs/guides/channels/TELEGRAM.md)
	go run ./cmd/faketelegram
email-fake: ## Servidor de correo falso local (IMAP y SMTP) para probar el canal de correo (cmd/fakeemail, docs/guides/email/README.md)
	go run ./cmd/fakeemail
whatsapp-hello: ## Envía la plantilla hello_world al número de prueba (docs/guides/channels/WHATSAPP_CLOUD_API.md)
	@bash scripts/channels/whatsapp.sh hello
whatsapp-fake: ## Meta falso local para probar WhatsApp sin cuenta de Meta (cmd/fakemeta, guía de WhatsApp)
	go run ./cmd/fakemeta
meta-fake: ## Meta falso local para probar Messenger e Instagram sin app de Meta (cmd/fakemetachat, docs/guides/channels/MESSENGER_INSTAGRAM.md)
	go run ./cmd/fakemetachat
pay-fake: ## Proveedores de pago falsos locales (Mercado Pago, Stripe, Bancard, Pagopar, dLocal Go) para probar los cobros sin cuenta (cmd/fakepay, docs/guides/catalog/payments/)
	go run ./cmd/fakepay
ai-fake: ## Proveedor de IA falso local (compatible con OpenAI y Anthropic) para probar la IA sin cuenta (cmd/fakeai, docs/guides/ai/README.md)
	go run ./cmd/fakeai
sso-fake: ## Proveedor OIDC falso local para probar el inicio de sesión por empresa (cmd/fakeoidc, docs/guides/sso/README.md)
	go run ./cmd/fakeoidc
chatwoot-ref: ## Clona/actualiza Chatwoot en ../chatwoot como referencia de solo lectura para Claude
	@bash scripts/reference/chatwoot.sh

# ---------- Desarrollo ----------
.PHONY: dev gen lint test test-race test-int e2e migrate check bundle-check licenses
dev: infra-up ## Infra + migraciones + usuario de BD de la app + backend + frontend en modo desarrollo
ifneq ($(HAS_GO),)
	go run ./cmd/omni migrate up
	@bash scripts/db/create-app-user.sh
	go run ./cmd/omni all & $(if $(HAS_WEB),pnpm -C web dev,wait)
else
	@echo "Aún no hay go.mod: crea el walking skeleton (docs/plan/06, tarea 0.12)."
endif

gen: ## Regenera código desde contratos y SQL (bundle OpenAPI + Orval, oapi-codegen, sqlc)
ifneq ($(HAS_WEB),)
	pnpm -C web gen
endif
ifneq ($(HAS_GO),)
	go generate ./...
	@if [ -f sqlc.yaml ]; then sqlc generate; fi
endif
	@echo "gen: ok"

lint: ## Linters (golangci-lint, eslint, typecheck) y escaneo de secretos
ifneq ($(HAS_GO),)
	golangci-lint run ./...
endif
ifneq ($(HAS_WEB),)
	pnpm -C web lint
	pnpm -C web typecheck
endif
	@if command -v gitleaks >/dev/null; then gitleaks git --no-banner --redact .; else echo "gitleaks no instalado (make bootstrap)"; fi
	@echo "lint: ok"

test: ## Tests unitarios
ifneq ($(HAS_GO),)
	go test ./...
endif
ifneq ($(HAS_WEB),)
	pnpm -C web test
endif
	@echo "test: ok"

test-race: ## Tests Go con detector de carreras
	@$(if $(HAS_GO),go test -race ./...,echo "sin código Go todavía")

test-int: ## Tests de integración (Testcontainers, requiere Docker)
	@$(if $(HAS_GO),go test -tags=integration -timeout 20m ./...,echo "sin código Go todavía")

test-load: ## Línea base de carga corta (spec 0016; perfil nocturno: LOAD_RATE=200 LOAD_SECONDS=600)
	@$(if $(HAS_GO),go test -tags='integration load' -run TestLoad_IngestionBaseline -timeout 10m -v ./internal/bootstrap,echo "sin código Go todavía")

e2e: ## E2E completo: infra, backend con proveedores falsos y Playwright (lo mismo que el CI). ARGS="e2e/x.spec.ts" para uno
	@$(if $(HAS_WEB),bash scripts/e2e.sh $(ARGS),echo "sin frontend todavía")

.PHONY: app-up app-down
app-up: ## Backend en Docker (perfil app): omni-migrate, usuario de BD de la app, omni en 127.0.0.1:8080 y omni-worker
	$(COMPOSE) --profile app build omni-migrate
	$(COMPOSE) --profile app run --rm omni-migrate
	@bash scripts/db/create-app-user.sh
	$(COMPOSE) --profile app up -d --wait omni omni-worker
app-down: ## Para el backend en Docker (conserva los datos)
	$(COMPOSE) --profile app stop omni omni-worker

.PHONY: prod-local-up prod-local-down
prod-local-up: ## Prueba la instalación de producción (deploy/compose) con imágenes locales en https://localhost:8443
	@bash scripts/prod-local.sh up
prod-local-down: ## Para la prueba de producción local (conserva los datos; `bash scripts/prod-local.sh reset` los borra)
	@bash scripts/prod-local.sh down

migrate: ## Aplica migraciones (con MIGRATION_DATABASE_URL, el usuario dueño)
	@$(if $(HAS_GO),go run ./cmd/omni migrate up,echo "sin código Go todavía")

# Código generado que debe estar en el repo y al día (el CI falla si `make gen` lo cambia).
GENERATED := contracts/openapi/dist web/packages/api-client '*.gen.go' '*.gen.ts' '*/sqlcgen/*'
bundle-check: ## Falla si la carga inicial del dashboard supera 300 KB gzip (ADR-0023, ADR-0048)
ifneq ($(HAS_WEB),)
	pnpm -C web check:bundle
endif

licenses: ## Falla si una dependencia usa una licencia no permitida (ADR-0027)
ifneq ($(HAS_GO),)
	go run ./scripts/licenses
endif

check: gen lint test bundle-check licenses ## Lo que ejecuta el CI. Una tarea no está terminada si falla
	@if [ -n "$$(git status --porcelain -- $(GENERATED) 2>/dev/null)" ]; then git status --short -- $(GENERATED); echo "ERROR: el código generado no está al día; ejecuta 'make gen' y haz commit"; exit 1; fi
	@echo "check: ok"
