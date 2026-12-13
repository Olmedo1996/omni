# 0016 · Línea base de carga

**Estado:** Implemented · **Módulo dueño:** platform · **Fecha:** 2026-12-13

## 1. Problema
No sabemos cuánto aguanta la ingesta (webhook → recibo → job → contacto → conversación → mensaje) ni si una regresión la empeora. Chatwoot sufre retrasos de minutos bajo carga (`docs/research/chatwoot-issues.md`, #15204).

## 2. Objetivos / No objetivos
- Objetivo: un test repetible (local y nocturno) que envíe tráfico del simulador (ADR-0025) a una tasa dada y compruebe SLOs de ingesta.
- No objetivos: k6 u otra herramienta externa (infraestructura nueva requiere ADR); carga de lectura/UI; pruebas de WebSocket (la medición NOTIFY vs Valkey queda pendiente).

## 3. Decisión: test en Go, no k6
La spec 0000 mencionaba k6. Se usa un test de Go (`internal/bootstrap/load_test.go`, tags `integration load`) porque reutiliza `testkit`, el simulador y las comprobaciones de BD sin añadir binarios ni dependencias. Si se necesita carga distribuida o contra un despliegue real, se propone k6 en una ADR.

## 4. Perfil
`LOAD_RATE` eventos/s (200 en el perfil nocturno) durante `LOAD_SECONDS` (600), contactos repartidos en `LOAD_CONTACTS` (200), un evento de cada diez enviado dos veces. El límite por IP se desactiva en el test porque todo viene de una dirección.

## 5. SLOs iniciales
| SLO | Valor | Origen |
|---|---|---|
| Todas las entregas responden 200 | 100 % | spec 0010 |
| p95 de la respuesta del webhook | ≤ 500 ms (medido: ~35 ms) | `LOAD_P95_MS` |
| Un mensaje por evento distinto; ≤ 1 conversación activa por contacto | exacto | spec 0000 §12 |
| Caudal sostenido de punta a punta (primer envío → último mensaje guardado) | ≥ 150 msg/s | `LOAD_MIN_RATE` |

**Hallazgo y corrección.** El webhook respondía en ~35 ms (p95) a 200 eventos/s, pero el procesamiento sostenía solo ~100 msg/s en 4 núcleos, con un pool de 4 o de 20 conexiones. La causa no era la base de datos (cada job tarda ~8 ms): River recoge como máximo `MaxWorkers` trabajos por cada `FetchCooldown` (100 ms por defecto), es decir ~100 jobs/s por cola. Con `FetchCooldown` de 10 ms (`jobs.FetchCooldown`) se miden 200 msg/s de punta a punta (4 000 eventos en 20 s, sin retraso al terminar). Una cola ociosa no se consulta más a menudo: el cooldown solo separa recogidas consecutivas.
El SLO de caudal se fija en 150 msg/s (margen sobre lo medido para evitar falsos positivos en un runner compartido) y se endurecerá con los datos de las ejecuciones nocturnas. **Perfil completo ejecutado en local (4 núcleos, PostgreSQL 16):** 120 000 eventos (132 000 entregas) en 10 min, respuesta p95 = 52 ms y p99 = 67 ms, 200 msg/s sostenidos y 32 ms para vaciar la cola al terminar.

### Fanout realtime (NOTIFY vs Valkey)
`TestLoad_RealtimeFanout` (mismo perfil, 8 sockets): p95 de entrega 1,5 ms, sin eventos perdidos; SLO p95 ≤ 1 s. Resultado y decisión en ADR-0041.

## 6. Cómo se ejecuta
`make test-load` (perfil corto) o `LOAD_RATE=200 LOAD_SECONDS=600 go test -tags='integration load' -run TestLoad_IngestionBaseline -timeout 30m ./internal/bootstrap`. El workflow `nightly-load.yml` lo ejecuta cada noche.
