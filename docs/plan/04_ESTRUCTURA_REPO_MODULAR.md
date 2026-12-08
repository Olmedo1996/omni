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
├── tests/                        # solo lo transversal; los tests de un módulo van junto a su código
│   ├── testkit/                  # ayudas Go comunes (API completa, sesión, datos)
│   ├── isolation/                # suite de aislamiento entre empresas + un registro por módulo (spec 0005)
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

## 3. Frontend: hexagonal por módulos (ADR-0036)

En el frontend el equivalente a un módulo Go es un **módulo** con el mismo nombre y las mismas capas. Los demás solo usan su `index.ts`. Detalle y reglas en `web/CLAUDE.md`.

```text
web/apps/dashboard/src/
├── app/                    # router, RouterContext { container, queryClient }, composición de rutas
│   └── routes/             # root-route.tsx + index.ts que une los routes.ts de cada módulo
├── modules/
│   ├── identity/
│   │   ├── index.ts        # ★ API pública del módulo
│   │   ├── domain/         # tipos y reglas puras
│   │   ├── application/use-cases/   # casos de uso (fábricas createX(port))
│   │   ├── ports/          # interfaces hacia el exterior
│   │   ├── adapters/       # implementan los ports con el cliente generado (@omni/api-client)
│   │   └── presentation/   # routes.ts, pages/, components/ (solo props), hooks/, view-models/, realtime/, store/
│   ├── tenancy/
│   ├── conversations/
│   └── …
├── shared/
│   ├── di/                 # container.ts (composition root manual) + container-context.tsx
│   └── http/               # errores HTTP sin dominio
└── main.tsx
```

Equivalencias con el backend:

| Backend (Go) | Frontend |
|---|---|
| `domain/` | `domain/` |
| `app/` (casos de uso) + interfaces | `application/use-cases/` + `ports/` |
| `adapters/http`, `adapters/postgres` | `adapters/` (cliente generado, WS) |
| handlers HTTP | `presentation/` (rutas, páginas, hooks, componentes) |
| `module.go` (cableado) | `shared/di/container.ts` |
| paquete raíz del módulo | `index.ts` |

Reglas verificadas por `src/test/architecture.test.ts` (ADR-0036):
- Un módulo, `app/` y `shared/` importan otro módulo solo por `@/modules/<m>` (su `index.ts`); la excepción es `shared/di/container.ts`.
- `domain/`, `application/` y `ports/` no dependen de React, TanStack ni `@omni/*`; `adapters/` no depende de React ni TanStack.
- Solo `adapters/` importa `@omni/api-client` (los tests pueden usar `@omni/api-client/msw`).
- `presentation/components/` no usa hooks de datos, páginas, el contenedor ni React Query.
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
