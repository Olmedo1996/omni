# 04 · Estructura del repositorio modular

Objetivo: que **dos personas (o dos sesiones de Claude) trabajen en módulos distintos sin pisarse**. Eso se consigue con tres cosas: carpetas con dueño claro, una API pública por módulo, y reglas de dependencia **verificadas automáticamente** (no solo escritas).

## 1. Árbol completo

```text
omni/
├── CLAUDE.md                     # contexto raíz para Claude (corto)
├── README.md
├── go.mod                        # un único módulo Go: github.com/<tu-usuario>/omni
├── mise.toml                     # versiones fijadas de Go, Node, pnpm
├── Makefile                      # make dev | test | lint | gen | migrate
├── docker-compose.yml            # postgres(+pgvector), redis, minio, otel-lgtm, mailpit
├── .claude/                      # agentes, skills, hooks, settings (ver 05)
├── .github/
│   ├── workflows/ci.yml
│   ├── CODEOWNERS
│   └── pull_request_template.md
├── docs/                         # tus docs actuales + plan/ + adr/ + research/
│   ├── adr/0001-....md           # una ADR por archivo
│   └── research/                 # inventarios funcionales, issues; private/ ignorado por git
├── specs/                        # una carpeta por feature: spec.md, plan.md, tasks.md
│   └── 0001-inbound-message/
├── contracts/
│   ├── openapi/                  # openapi.yaml (fuente de verdad) dividido por módulo
│   │   ├── openapi.yaml
│   │   └── paths/conversations.yaml ...
│   └── events/                   # JSON Schema de eventos (realtime e integración)
├── cmd/
│   └── omni/main.go              # subcomandos: api | ingest | worker | realtime | migrate | all
├── internal/
│   ├── CLAUDE.md                 # reglas de backend
│   ├── platform/                 # infraestructura compartida, SIN lógica de negocio
│   │   ├── config/  db/  tx/  jobs/  outbox/  httpx/  auth/  tenancy/
│   │   ├── realtime/  storage/  crypto/  ratelimit/  observability/  clock/  id/
│   ├── bootstrap/                # cablea módulos (composition root)
│   └── modules/
│       ├── identity/  tenancy/  contacts/  teams/  inboxes/
│       ├── conversations/  messaging/  assignments/
│       ├── channels/             # adaptadores de proveedores
│       │   ├── simulator/  webchat/  whatsapp/  email/ ...
│       ├── integrations/  automation/  notifications/  audit/
│       └── analytics/  billing/  ai/            # más adelante
├── migrations/                   # goose, nombres con timestamp (evita choques)
├── db/queries/<module>/*.sql     # consultas sqlc por módulo
├── sqlc.yaml
├── web/                          # workspace pnpm
│   ├── CLAUDE.md                 # reglas de frontend
│   ├── pnpm-workspace.yaml
│   ├── apps/
│   │   ├── dashboard/            # SPA de agentes/admin (Vite + React)
│   │   └── widget/               # widget de chat web embebible (ligero, origen propio)
│   └── packages/
│       ├── ui/                   # design system: shadcn/ui + tokens + componentes base
│       ├── api-client/           # GENERADO por Orval (no editar a mano)
│       ├── realtime-client/      # cliente WS tipado + reconexión
│       └── config/               # biome, tsconfig, tailwind preset compartidos
├── tests/
│   ├── e2e/                      # Playwright
│   └── load/                     # k6
└── scripts/
```

## 2. Backend: anatomía de un módulo hexagonal

Ejemplo `internal/modules/conversations/`:

```text
conversations/
├── conversations.go        # ★ API PÚBLICA del módulo: interfaz Service + tipos DTO exportados + New()
├── events.go               # eventos que publica (structs versionados)
├── domain/                 # entidades, value objects, invariantes, errores de dominio. Cero imports de infra.
│   ├── conversation.go     #   type Conversation struct; func (c *Conversation) Resolve(by Actor) error
│   ├── status.go           #   máquina de estados: transiciones legales
│   └── conversation_test.go
├── app/                    # casos de uso (commands/queries), transacciones, autorización
│   ├── create_or_reopen.go
│   ├── assign.go
│   ├── ports.go            #   interfaces que el caso de uso NECESITA (Repository, Clock, Publisher)
│   └── *_test.go           #   tests con fakes de los puertos
├── adapters/
│   ├── postgres/           #   implementa ports.Repository con sqlc
│   │   └── repo_test.go    #   integración con Testcontainers
│   └── http/               #   handlers generados por oapi-codegen → llaman a app
└── module.go               # Register(deps) → construye adaptadores y devuelve Service
```

Reglas:
1. `domain` no importa nada de `app`, `adapters`, `platform` (excepto tipos puros como `id`, `clock`).
2. `app` importa `domain` y sus propios `ports`.
3. **Otro módulo solo puede importar el paquete raíz** (`conversations`), nunca `conversations/domain|app|adapters`. Go no lo impide solo con `internal/`, así que lo verificamos con **`depguard`** o **`go-arch-lint`** en `golangci-lint` (falla el CI).
4. Comunicación entre módulos: llamada síncrona a la interfaz pública cuando necesitas respuesta inmediata; evento (job River) para reacciones (`MessageCreated` → assignment, automation, realtime, ai).
5. Cada módulo es dueño de sus tablas. Prohibido `JOIN` a tablas de otro módulo en consultas de negocio (sí en `analytics` con read models).
6. No crees interfaces "por si acaso": solo puertos que tengan ≥2 implementaciones (real + fake de test) o que crucen un límite.

**Transacciones que cruzan módulos** (p. ej. crear contacto + conversación + mensaje al procesar un webhook): un caso de uso orquestador en `messaging/app` usa `platform/tx` para abrir la transacción y la pasa por `context` a los servicios públicos de `contacts` y `conversations`. Mismo monolito, misma BD: es aceptable y mucho más simple que sagas. Documentarlo en ADR.

## 3. Frontend: "hexagonal por features"

En el frontend el equivalente a un módulo es una **feature**. Cada feature tiene capas internas, y las demás solo usan su `index.ts`.

```text
web/apps/dashboard/src/
├── app/                    # arranque: providers (QueryClient, Router, Theme, i18n), layout raíz
├── routes/                 # TanStack Router file-based. RUTAS FINAS: solo componen features
│   ├── __root.tsx
│   ├── _auth/inbox/$inboxId/conversations/$conversationId.tsx
│   └── _auth/settings/inboxes/...
├── features/
│   ├── conversations/
│   │   ├── index.ts        # ★ API pública: exporta componentes/hooks que otras partes pueden usar
│   │   ├── api/            # hooks de TanStack Query que envuelven el cliente generado + mapeos
│   │   ├── model/          # tipos de vista, lógica pura (selectores, formateo, reglas de UI). Testeable sin React
│   │   ├── realtime/       # handlers de eventos WS → actualizan la caché de Query
│   │   ├── ui/             # componentes de presentación (reciben props, sin fetch)
│   │   ├── containers/     # conectan api + model + ui
│   │   └── store.ts        # Zustand SOLO si hay estado UI compartido de la feature
│   ├── composer/           # editor de respuesta, macros, adjuntos, emojis
│   ├── contacts/
│   ├── inbox-list/
│   ├── assignments/
│   ├── automation/
│   ├── settings-inboxes/
│   ├── command-palette/
│   └── auth/
├── shared/                 # utilidades sin dominio: hooks genéricos, formatters, i18n
└── main.tsx
```

Equivalencias con hexagonal:

| Backend | Frontend |
|---|---|
| `domain/` | `model/` (lógica pura, sin React ni fetch) |
| `ports` + `adapters/http` | `api/` (único sitio que habla con el backend) y `realtime/` |
| `app/` (casos de uso) | `containers/` + hooks |
| presentación | `ui/` |
| API pública del módulo | `index.ts` |

Reglas verificadas con **Biome** (`noRestrictedImports` por carpeta, ADR-0035; o `dependency-cruiser` si no alcanza):
- `features/A` no puede importar `features/B/<interno>`; solo `features/B` (su `index.ts`).
- `ui/` no importa `api/`.
- `routes/` solo importa de `features/*` y `shared/`.
- `packages/api-client` solo se importa desde `features/*/api`.
- `packages/ui` no importa nada de `apps/`.

**Design system primero** (`packages/ui`): tokens (colores, espaciado, radios, tipografía), modo oscuro, y los ~15 componentes base antes de construir pantallas. Así dos personas haciendo pantallas distintas producen una UI coherente.

## 4. Contratos: la clave del trabajo en paralelo

```
contracts/openapi/*.yaml ──oapi-codegen──► internal/modules/*/adapters/http (interfaces strict server)
                         └──Orval────────► web/packages/api-client (cliente + hooks + mocks MSW)
```
1. Se acuerda y fusiona primero el **PR del contrato** (pequeño, revisable).
2. Backend implementa la interfaz generada. Frontend trabaja contra **mocks MSW generados** el mismo día.
3. CI ejecuta `make gen` y falla si hay diferencias (*drift*).
4. Eventos realtime: JSON Schema en `contracts/events/` → tipos TS generados (p. ej. `json-schema-to-typescript`) y structs Go.

## 5. Reglas para no chocar (personas y sesiones de Claude)

| Recurso compartido | Regla |
|---|---|
| `contracts/` | PR propio, pequeño, revisado antes que la implementación. |
| `migrations/` | Nombres con timestamp (`goose create` lo hace por defecto; no uses `-s`, que es secuencial y provoca choques entre ramas). Una migración por PR, nunca editar una ya fusionada. Migraciones *expand/contract* (compatibles con la versión anterior del código). |
| `internal/platform/` | Cambios con revisión del dueño (CODEOWNERS); nunca lógica de negocio aquí. |
| `web/packages/ui` | Componentes nuevos por PR propio; las features no modifican primitivas, las componen. |
| Archivos generados | Nunca editar a mano (un hook de Claude lo bloquea, ver 05). |
| Ramas | Cortas (1–3 días), una tarea = una rama = un PR. |

`CODEOWNERS` de ejemplo (cuando haya 2+ personas):
```
/contracts/                 @diego
/internal/platform/         @diego
/internal/modules/channels/ @otro-dev
/web/                       @otro-dev @diego
/migrations/                @diego
```

## 6. Comandos del Makefile (los que usará también Claude)

```make
dev:        docker compose up -d && mise exec -- go run ./cmd/omni all & pnpm -C web dev
gen:        oapi-codegen + sqlc generate + pnpm -C web gen      # todo lo generado
lint:       golangci-lint run ./... && pnpm -C web lint && pnpm -C web typecheck
test:       go test ./...  &&  pnpm -C web test
test-race:  go test -race ./...
test-int:   go test -tags=integration ./...                      # Testcontainers
e2e:        pnpm -C web e2e
migrate:    go run ./cmd/omni migrate up
check:      gen lint test                                        # lo que corre el CI
```
Tener **un comando único `make check`** es lo más útil para Claude: le dices "ejecuta `make check` y no termines hasta que pase".
