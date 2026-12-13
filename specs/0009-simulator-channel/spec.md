# 0009 · Canal simulador

**Estado:** Implemented (2026-12-13; decisiones tomadas por Claude por encargo de Diego: «spec e implementación a la vez y acepto tus recomendaciones») · **Módulo dueño:** channels (`internal/modules/channels`) · **Fecha:** 2026-12-13

> Backlog: [spec 0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs), Fase 2, cubre Ch1. Depende de la [0008](../0008-inboxes-and-connections/spec.md). Decisión: [ADR-0025](../../docs/adr/0025-simulator-channel.md). Sin él no hay forma de probar la ingesta (0010) ni la carga (0016).

## 1. Problema
Los proveedores reales son lentos, caros y no reproducibles: no se puede pedirles que manden el mismo webhook diez veces a la vez, en desorden o con la firma rota. Hace falta un proveedor falso **de primera clase** que se conecte como cualquier otro y emita webhooks firmados con fallos a demanda.

## 2. Objetivos / No objetivos
**Objetivos**
- Proveedor `simulator` en el registro de `integrations`: se conecta, cifra su secreto y es único por cuenta en toda la plataforma como cualquier canal.
- Esquema de firma de webhooks (`channels.Sign/Verify`, HMAC-SHA256 con marca de tiempo firmada) que la 0010 usará para verificar.
- Evento normalizado `channels.InboundEvent` (lo que todo adaptador entrega al núcleo) y su validación de forma.
- `simulator.Sender`: envía webhooks firmados y inyecta duplicados (concurrentes), desorden (con semilla), retrasos y fallos (firma mala, marca antigua, cuerpo truncado).
- `SIMULATOR_ENABLED`: activo por defecto fuera de producción, desactivado en producción.

**No objetivos**
- El endpoint `POST /webhooks/{token}`, `webhook_receipts` y el procesamiento → 0010.
- Envío saliente hacia el simulador y sus fallos (timeouts, 5xx del «proveedor») → 0012, que añade un receptor falso aquí.
- Pantalla o API para disparar escenarios: se usa desde tests y desde el cliente Go (la 0016 lo usa para k6).

## 3. Actores y permisos
Admin de la empresa conecta un `simulator` como cualquier proveedor (permiso `inboxes.manage`, spec 0008). El simulador no añade permisos ni endpoints.

## 4. Flujos
1. **Conectar:** `Prepare` (cuenta `[a-z0-9._-]{1,64}` en minúsculas + `signing_secret` ≥ 16 caracteres) → `Verify` (sin red: solo respeta el `ctx`) → `ConnectTx`. El secreto va cifrado (ADR-0040).
2. **Emitir:** `Sender.Send(ctx, eventos, Plan)` → una petición firmada por entrega, con `X-Omni-Timestamp` y `X-Omni-Signature: v1=<hex>`.
3. **Verificar (0010):** `channels.Verify(secreto, firma, marca, cuerpo, ahora, tolerancia)` y `simulator.Parse(cuerpo)`.

## 5. Reglas e invariantes
- Firma = HMAC-SHA256(secreto, `marca "." cuerpo`); la marca **forma parte del mensaje firmado** (no se puede reutilizar un cuerpo viejo con cabecera nueva). Comparación en tiempo constante. Tolerancia simétrica (pasado y futuro).
- `Parse` rechaza JSON mal formado, campos desconocidos, datos sobrantes, 0 o más de 100 eventos y eventos inválidos; el error nunca incluye el cuerpo.
- Un evento `message`/`echo`/`reaction` exige `message_id`; un `status` exige `message_id` y un estado entre `sent|delivered|read|failed`; `event_id`/`contact_ref`/`message_id` ≤ 255.
- Los errores de validación del proveedor nombran el campo, nunca el valor.
- Solo `internal/bootstrap` importa `channels/simulator` (depguard `channels-providers`): el núcleo no depende de proveedores (ADR-0007).

## 6. Concurrencia e idempotencia
El simulador **produce** la concurrencia; no tiene estado compartido. `Plan.Parallel` lanza entregas simultáneas (acotadas por un semáforo) y `Plan.Duplicates` repite cada evento; el resultado de cada entrega se devuelve en orden de lanzamiento. Quien corrige duplicados es la 0010 (PostgreSQL).

## 7. Contratos
Sin OpenAPI. API Go de `channels`: `Sign`, `Verify`, `InboundEvent`, `Kind`, constantes de estado, `HeaderTimestamp`, `HeaderSignature`, errores `ErrBadSignature|ErrBadTimestamp|ErrStaleTimestamp`. Configuración: `SIMULATOR_ENABLED` (bool; por defecto `true` salvo `APP_ENV=production`).

## 8. Datos
Ninguna tabla ni migración. Usa `channel_connections` de la 0008. Referencia Chatwoot: el canal `Channel::Api` es lo más parecido; omni no tiene canal API genérico en el MVP (spec 0000 §2).

## 9. UX
El proveedor aparece en `GET /api/v1/providers` con sus dos campos y se crea desde el formulario genérico de la 0008 (no hay UI propia).

## 10. Observabilidad
El `Sender` no registra nada (es herramienta de pruebas). Ningún error incluye secreto, firma ni cuerpo.

## 11. Tests
Unitarios: firma (cuerpo alterado, secreto, marca vieja/futura/inválida, marca intercambiada), validación de eventos, `Parse`, `Sender` (orden, duplicados concurrentes, semilla, retraso, cancelación, fallos, 5xx y error de transporte), configuración. Integración (PostgreSQL real): conexión del simulador, secreto no legible, cuenta única entre empresas sin filtrar datos de la otra.

## 12. Criterios de aceptación
- [x] Conectar un `simulator` cifra el secreto y la misma cuenta no puede estar activa en dos empresas (`TestSimulatorConnectsLikeAnyProvider`).
- [x] Cada fallo inyectado lo rechaza `Verify`/`Parse` con su error propio (`TestFaults`, `TestVerifyRejects`).
- [x] 10 entregas concurrentes del mismo evento llegan las 10 veces (`TestDuplicatesAreConcurrentAndCounted`).
- [x] La misma semilla da el mismo orden y distinto del original (`TestShuffleIsDeterministicPerSeedAndReorders`).
- [x] En producción el simulador no se registra salvo `SIMULATOR_ENABLED=true` (`TestLoad_SimulatorEnabled`).

## 13. Rollout
Detrás de `SIMULATOR_ENABLED`. Documentado en `LOCAL_SETUP.md` y `docs/channels/CAPABILITIES.md`.

## 14. Clarificaciones (recomendaciones de Claude aceptadas por encargo de Diego, 2026-12-13)
- P: ¿Dónde viven firma y evento normalizado? → R: en el paquete raíz `channels` (lo importa la 0010); el adaptador, en `channels/simulator`.
- P: ¿Se puede activar en producción? → R: sí con `SIMULATOR_ENABLED=true` explícito (entorno de carga), nunca por defecto.
- P: ¿Un evento por webhook o varios? → R: el `Sender` manda uno por petición; el receptor acepta hasta 100.

## 15. Preguntas abiertas
Ninguna. El receptor falso para el envío saliente se decide en la 0012.
