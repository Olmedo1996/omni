# ADR-0034 · Escalado horizontal como requisito de diseño

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-12-05

## Contexto
Objetivo de Diego: que una avalancha de usuarios o mensajes se resuelva **añadiendo máquinas**, no reescribiendo código. Si algo se rompe por volumen, debe ser por falta de infraestructura, no por diseño.

## Decisión
Toda pieza se diseña para poder tener N réplicas:
- **Procesos sin estado**: `api`, `ingest`, `worker` y `realtime` (ADR-0019) guardan el estado en PostgreSQL, Valkey o S3, nunca en memoria del proceso. Cualquier réplica atiende cualquier petición.
- **Escalado independiente por rol**: más `ingest` si llegan más webhooks, más `worker` si crece la cola (River), más `realtime` si hay más agentes conectados.
- **Corrección bajo concurrencia en PostgreSQL** (constraints, `ON CONFLICT`, `FOR UPDATE SKIP LOCKED`, `version`), nunca en mutex de Go: así da igual cuántas réplicas haya.
- **Absorber picos con colas**: los webhooks se aceptan rápido (`webhook_receipts`) y se procesan en segundo plano con concurrencia acotada, reintentos con backoff y rate limit por proveedor.
- **Límites explícitos**: pools de conexiones acotados, paginación en todas las colecciones, media en S3 y no en la BD.
- Particionado de `messages`, réplicas de lectura y *cells* solo cuando las mediciones lo pidan (Fase 7).

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Escalar verticalmente (máquina más grande) | Simple | Techo duro y punto único de fallo |
| Microservicios desde el inicio | Escalado fino | Complejidad prematura (ADR-0014) |
| **Monolito modular con roles sin estado (elegida)** | Escala horizontal con un solo binario | Requiere disciplina: nada de estado local |

## Consecuencias
- Positivas: la capacidad crece con réplicas; un fallo de una réplica no pierde datos.
- Negativas: más trabajo en idempotencia y concurrencia desde el día uno.
- Riesgo: PostgreSQL como cuello de botella. Mitigación: pruebas de carga k6 desde la Fase 2 y revisión de índices con datos reales.

## Cómo se verifica
Tests de integración con varias instancias de worker en paralelo; pruebas de carga k6 en CI nocturno (Fase 2); revisión `reviewer` de cualquier estado en memoria.
