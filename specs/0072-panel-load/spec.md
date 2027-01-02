# 0072 · Prueba de carga del panel de agentes

**Estado:** Approved · **Módulo dueño:** plataforma (pruebas) · **Fecha:** 2027-01-02

## 1. Problema
La prueba de carga nocturna (spec 0016) mide la entrada de mensajes y el tiempo real, pero no lo que hacen los agentes: leer la lista, abrir conversaciones, escribir notas y las lecturas que el panel repite solo (la ventana de llamadas cada 15 segundos, la campana). El plan (`docs/plan/01_CONSOLIDACION_Y_PREGUNTAS.md`, P5) apunta a 500 agentes a la vez y pide medirlo. Es uno de los puntos que Diego dejó para después de las llamadas (2026-12-30).

Chatwoot no trae una prueba de carga propia en su repositorio: lo medimos nosotros.

## 2. Objetivos / No objetivos
**Objetivos**
1. `TestLoad_AgentPanel`: N agentes trabajan una empresa con M conversaciones durante T segundos mientras los clientes siguen escribiendo, y se mide el p95 y los errores de cada operación del panel.
2. Correrla cada noche junto a la de la ingesta.

**No objetivos**
- Un navegador real: se mide la API que usa el panel.
- Varias máquinas o una base aparte: mide una instalación en una sola máquina, como la de Docker Compose (spec 0025).

## 3. Actores, tenant y permisos
Una empresa, un administrador y N agentes miembros de la bandeja.

## 4. Flujos
Cada agente repite sin pausas: la lista de abiertas (25), una conversación al azar, su hilo, una nota cada tres vueltas, `/calls/live` y la cantidad de avisos sin leer. Los clientes escriben `LOAD_PANEL_RATE` mensajes por segundo por el simulador.

## 5. Reglas (objetivos de servicio)
- Ninguna respuesta falla (todas 2xx).
- El p95 de cada operación queda por debajo de `LOAD_PANEL_P95_MS` (400 ms por defecto, 500 ms en la corrida nocturna).
- Cada nota se guarda una vez.

Como los agentes no hacen pausas, 200 agentes de la prueba piden mucho más que 500 personas reales, que hacen una acción cada pocos segundos.

## 6. Concurrencia e idempotencia
Las notas llevan su `client_message_id`; la prueba cuenta que no se dupliquen.

## 7. Contratos
Sin cambios.

## 8. Datos
Sin cambios.

## 9. UX
Nada.

## 10. Observabilidad y auditoría
El registro de la corrida muestra, por operación, cuántas, el p95, el p99 y los errores.

## 11. Tests
Es la prueba.

## 12. Criterios de aceptación
- [x] Medido el 2027-01-02 en una máquina de 4 núcleos con la base en la misma máquina: 200 agentes sin pausas, 3000 conversaciones y 30 segundos dieron 47.000 pedidos (1567 por segundo), sin errores y con un p95 de 140 a 292 ms según la operación (la lista es la más lenta).

## 13. Rollout
`.github/workflows/nightly-load.yml`, después de la prueba de ingesta.

## 14. Clarificaciones
- P: ¿k6 o Go? → R: Go, como la prueba de la spec 0016: usa el mismo servidor de prueba, sin instalar otra herramienta.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- Correrla en local: `go test -tags='integration load' -run TestLoad_AgentPanel -timeout 30m -v ./internal/bootstrap`, con `OMNI_TEST_PG_URL` como las pruebas de integración. Los perillas son `LOAD_PANEL_AGENTS`, `LOAD_PANEL_CONVERSATIONS`, `LOAD_PANEL_SECONDS`, `LOAD_PANEL_RATE` y `LOAD_PANEL_P95_MS`.
- La API suma hasta 50 personas a una bandeja por pedido, así que la prueba las suma de a 50.
