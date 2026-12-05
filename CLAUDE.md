# omni · plataforma omnicanal de atención al cliente

SaaS multi-tenant inspirado en Chatwoot (comportamiento, no código) con una UX propia orientada a productividad del agente (ver `docs/design/UX_PRINCIPLES.md`).
Backend Go (monolito modular + hexagonal), frontend Vite/React/TS por features. Docs en español; código, commits y contratos en inglés.

## Antes de cualquier tarea
0. Si te preguntan "¿qué toca ahora?", aplica la sección 2 de `docs/guides/PLAYBOOK_DESARROLLO.md`.
1. Lee la spec de la tarea en `specs/` (si no existe y la tarea no es trivial: para y propón crearla con `/spec`).
2. Lee los docs del área que vas a tocar:
   - mensajería/canales/concurrencia → `docs/MESSAGING_AND_CHANNELS.md`, `docs/plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md`
   - tenancy/seguridad → `docs/MULTITENANCY_SECURITY.md`
   - estructura/límites → `docs/plan/04_ESTRUCTURA_REPO_MODULAR.md`
   - canales concretos → `docs/guides/channels/` y la skill `/new-channel`
   - comportamiento de Chatwoot → `/chatwoot-ref` (copia local de solo lectura, si existe; nunca portar código)
   - decisiones → `docs/adr/` (las ADR "Accepted" mandan)
3. Inspecciona el código existente. No asumas que un archivo o dependencia existe.

## Comandos
- `make dev` · levanta docker compose + backend + frontend
- `make gen` · regenera OpenAPI (oapi-codegen + Orval) y sqlc. Ejecútalo tras cambiar `contracts/` o `db/queries/`
- `make check` · gen + lint + tests unitarios. **Una tarea no está terminada si `make check` falla.**
- `make test-int` · tests de integración (Testcontainers, requiere Docker)
- `make test-race` · tests con detector de carreras
- Un test Go concreto: `go test ./internal/modules/<mod>/... -run TestNombre`

## Reglas no negociables
- Tenant: todo dato de negocio lleva `tenant_id`; el tenant sale de la sesión/conexión validada, nunca del payload. Usa `tx.WithTenant`.
- Corrección bajo concurrencia la garantiza PostgreSQL (unique constraints, `ON CONFLICT`, `FOR UPDATE [SKIP LOCKED]`, `version`), nunca mutex de Go ni Redis.
- Todo procesamiento de mensajes es idempotente. Encola jobs con River `InsertTx` dentro de la misma transacción del cambio.
- Nada de llamadas de red (proveedores, S3) dentro de una transacción de BD.
- Un módulo solo importa el paquete raíz de otro módulo, nunca su `domain/`, `app/` o `adapters/`.
- No edites archivos generados (`web/packages/api-client/**`, `*.gen.go`, código sqlc) ni migraciones ya fusionadas: crea una nueva.
- No registres en logs contenido de mensajes, tokens, secretos ni payloads de webhooks.
- No añadas infraestructura ni dependencias grandes sin una ADR (`/adr`).
- No implementes funcionalidad no pedida. Si algo es ambiguo, pregunta o deja la suposición explícita.

## Al terminar una tarea, informa
1. Resumen · 2. Archivos cambiados · 3. Decisiones/suposiciones · 4. Tests ejecutados y resultado exacto · 5. Riesgos de seguridad/concurrencia · 6. Pendientes.
Si cambió comportamiento o contrato, actualiza la spec/docs en el mismo PR.

## Git
Ramas y títulos de PR (decisión de Diego, 05/12/2026):
- Escribir una spec: rama `spec/NNNN-slug` (el mismo nombre que la carpeta `specs/NNNN-slug`), PR `docs(specs): NNNN <qué define la spec>`.
- Implementar una spec: rama `feat/NNNN-slug`, PR `feat(<modulo>): <qué hace> (spec NNNN)`.
- Fuera de specs: `feat|fix|chore|docs/<modulo>-<desc>`, PR en Conventional Commits con ámbito (`fix(whatsapp): …`, `docs(adr): …`).
- El título del PR describe el cambio en una frase que se entienda sin abrirlo. Nunca títulos genéricos ("update", "changes", "wip") ni nombres de rama automáticos.
Conventional Commits. PR pequeño con la plantilla. Nunca `push --force` a `main`.
No añadas trailers `Co-Authored-By` ni otras líneas de atribución de IA a los mensajes de commit (decisión de Diego). El autor del commit es quien lo ejecuta.
