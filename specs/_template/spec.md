# NNNN · <Nombre de la feature>

**Estado:** Draft | Approved | Implemented · **Módulo dueño:** … · **Fecha:** …

## 1. Problema
Qué duele hoy (en Chatwoot o para el usuario) y por qué importa. Enlaces a `docs/research/`.

## 2. Objetivos / No objetivos

## 3. Actores, tenant y permisos
Quién hace qué, en qué tenant/inbox/equipo, con qué rol. Qué pasa si no tiene permiso.

## 4. Flujos
### Principal
### Alternativos y de fallo

## 5. Reglas de negocio e invariantes
(Ej.: "solo una conversación activa por contacto+inbox".)

## 6. Concurrencia e idempotencia
- ¿Qué operaciones pueden ocurrir a la vez? ¿Qué pasa si se repiten?
- Mecanismo: constraint / ON CONFLICT / FOR UPDATE / SKIP LOCKED / version / idempotency key.

## 7. Contratos
- API (OpenAPI): endpoints, códigos de error (409, 422, 429).
- Eventos emitidos (nombre, versión, payload sin PII innecesaria).
- Eventos realtime.

## 8. Datos
Tablas/columnas nuevas, índices, constraints, migración, retención.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (tabla/campo @ versión) | omni | Por qué cambia |
|---|---|---|---|
| | | | |
Fuente: `docs/research/` (vía `/chatwoot-ref`). Describe el modelo, no copies el esquema.

## 9. UX
Pantallas afectadas, estados (cargando, vacío, error, sin conexión), atajos de teclado, principios de `docs/design/UX_PRINCIPLES.md`.

## 10. Observabilidad y auditoría
Métricas, logs (sin contenido), spans, entradas de audit.

## 11. Tests
- Unitarios · Integración · Concurrencia · Aislamiento de tenant · E2E
- Suite de aislamiento (`tests/isolation`, spec 0005): operaciones, jobs y tablas nuevas que se declaran, y qué casos de `docs/MULTITENANCY_SECURITY.md` §9 se añaden.

## 12. Criterios de aceptación
- [ ] Dado … cuando … entonces …

## 13. Rollout
Feature flag, migración de datos, compatibilidad.

## 14. Clarificaciones
Decisiones tomadas en el interrogatorio y en `/clarify` (`- P: … → R: …`, con fecha).

## 15. Preguntas abiertas
