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
| Caudal sostenido de punta a punta (primer envío → último mensaje guardado) | ≥ 80 msg/s | `LOAD_MIN_RATE` |

**Hallazgo.** El webhook responde en ~35 ms (p95) a 200 eventos/s, pero el procesamiento sostiene ~100 msg/s en una máquina de 4 núcleos, con un pool de 4 o de 20 conexiones (no escala con el pool): a 200 msg/s el trabajo acumula retraso. El objetivo de 200 msg/s del MVP **no se cumple todavía**; el SLO se fija en el caudal medido (80) para detectar regresiones y se sube cuando se encuentre el cuello de botella (candidatos: serialización por empresa al numerar conversaciones, ritmo de recogida de River). Es trabajo pendiente explícito, no un valor aceptado.

## 6. Cómo se ejecuta
`make test-load` (perfil corto) o `LOAD_RATE=200 LOAD_SECONDS=600 go test -tags='integration load' -run TestLoad_IngestionBaseline -timeout 30m ./internal/bootstrap`. El workflow `nightly-load.yml` lo ejecuta cada noche.
