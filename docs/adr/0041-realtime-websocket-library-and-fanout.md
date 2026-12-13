# ADR-0041 · Biblioteca WebSocket y fanout por LISTEN/NOTIFY

**Estado:** Accepted (decisión de Claude por encargo de Diego, 2026-12-13; revisable) · **Fecha:** 2026-12-13

## Contexto
La ADR-0010 acepta WebSockets para la UI de agentes. La spec 0013 necesita (1) una biblioteca de WebSocket y (2) una forma de que un evento originado en cualquier réplica llegue a los sockets de todas, sin añadir infraestructura (regla de CLAUDE.md) y sin que un evento salga si su transacción hace rollback.

## Decisión
- Biblioteca: `github.com/coder/websocket` (sin dependencias propias, `context` en toda la API, comprobación de `Origin` incluida). Ya figuraba como dependencia indirecta del módulo.
- Fanout: **PostgreSQL LISTEN/NOTIFY** sobre el canal `omni_realtime`. El módulo publica con `pg_notify` **dentro de la transacción del cambio**: se entrega al hacer commit, en orden de commit, y nunca si hay rollback. Cada réplica escucha en una conexión propia (fuera del pool) y reparte a sus sockets.
- El evento lleva ids y posiciones, nunca texto de mensajes (el cliente vuelve a pedir lo que puede leer; además el límite de NOTIFY es 8000 bytes).
- Presencia y «escribiendo» (efímeros) irán en Valkey en una spec posterior; no usan NOTIFY.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Valkey pub/sub | Ya existe para límites | El evento puede salir antes del commit o con rollback; hay que reconciliar; Valkey es opcional en desarrollo |
| `gorilla/websocket` | Muy extendida | Archivada durante años, API sin `context` |
| SSE | Más simple | ADR-0010 ya eligió WebSocket; sin canal de vuelta para presencia |
| Outbox + poller | Entrega garantizada | Latencia de sondeo, más tablas |

## Consecuencias
Positivas: sin infraestructura nueva; consistencia con la transacción; orden estable. Negativas: NOTIFY es «a lo sumo una vez» (una réplica desconectada pierde eventos) → al reconectar el listener se envía `resync` y la UI refresca lo visible; todas las réplicas reciben todos los eventos (el filtro por empresa e inbox se hace en proceso, comprobado por tests); NOTIFY serializa en commit, por lo que a muy alto volumen habría que pasar a Valkey o a un bus dedicado (se medirá en 0016).
Riesgos: un socket abierto no se entera de que le quitaron un inbox → se revisa el acceso cada minuto y la conexión vive 30 minutos como máximo; un cliente lento se expulsa; 8 sockets por persona.

## Cómo se verifica
`TestRealtime_AuthorizedFanout` (empresa ajena y agente sin inbox no reciben nada, `Origin` ajeno 403, sin sesión 401), `TestRealtime_LimitsConnectionsPerUser`, tests del hub y depguard (`realtime-*`).

## Medición (spec 0016, 2026-12-13)
`TestLoad_RealtimeFanout`: 8 sockets, ingesta a 200 mensajes/s durante 30 s (6 000 `message.created` por socket, ninguno perdido). Retraso desde que el evento se sella dentro de la transacción hasta que el socket lo lee: **p50 0,76 ms, p95 1,5 ms, p99 2,4 ms** (PostgreSQL 16 local, 4 núcleos). NOTIFY no es el cuello de botella a este volumen, así que **se mantiene** y Valkey pub/sub no se adopta para el fanout. Se revisará si el nocturno muestra p95 > 1 s o si aparecen cientos de réplicas escuchando.

## Referencias
ADR-0010, ADR-0008, `specs/0013-realtime-gateway/spec.md`.
