# 0013 · Gateway de tiempo real

**Estado:** Implemented (2026-12-13; decisiones de Claude por encargo de Diego) · **Módulo dueño:** realtime (`internal/modules/realtime`) · **Fecha:** 2026-12-13

> Backlog: [0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs), Fase 2. Depende de 0011 (y publica los cambios de 0012). Cubre Cv15. Referencias: ADR-0010, ADR-0041, [ARCHITECTURE](../../docs/ARCHITECTURE.md).

## 1. Problema
Sin tiempo real el agente recarga para ver mensajes nuevos, y un mensaje de otro compañero llega tarde (colisiones, ADR-0030). Chatwoot difunde por ActionCable/Redis sin ligar el evento a la transacción: puede llegar un evento de algo que luego hizo rollback.

## 2. Objetivos / No objetivos
**Objetivos**
- `GET /api/v1/realtime` (WebSocket) con la sesión y la empresa activa; exige `conversations.read`.
- Eventos `conversation.created`, `conversation.updated`, `message.created`, `message.updated` y `resync`, con **ids y posición, nunca texto**; el cliente vuelve a pedir lo que puede leer por la API.
- Cada persona recibe solo los eventos de **su empresa** y de **los inboxes que puede ver** (administrador: todos los de la empresa).
- Los eventos salen **al hacer commit** de la transacción que cambió el dato (y nunca si hay rollback), también entre réplicas.

**No objetivos**
- Presencia y «escribiendo» (Valkey, spec posterior); suscripciones por conversación (el filtro por inbox basta hoy); reanudar desde un `seq` (se usa `resync`); pantalla (0015).

## 3. Protocolo
Servidor → cliente, texto JSON: `{"v":1,"type":"message.created","inbox_id":"…","conversation_id":"…","message_id":"…","seq":7,"at":"…"}`. La empresa no se envía (la conexión ya es de una). `resync` no lleva ids: «puede que te hayas perdido eventos, refresca lo que estás viendo». El cliente ignora versiones y tipos que no conoce. Cliente → servidor: nada; un frame de datos cierra el socket.

## 4. Seguridad
- Misma autenticación que el resto de la API (cookie de sesión + empresa activa). Sin sesión → 401; sin permiso → 403.
- **`Origin`** obligatorio si el navegador lo envía: solo el origen público de la aplicación (anti *cross-site WebSocket hijacking*).
- Empresa e inbox se filtran **en proceso** por conexión; el test comprueba que una empresa ajena, incluso administradora, no recibe nada.
- Acceso revisado al conectar y **cada minuto**: si se le quita el inbox o la membresía, deja de recibir (o se cierra el socket) en ≤ 1 min. La conexión vive como máximo **30 minutos** (el navegador reconecta y se revalida todo).
- Límites: **8 sockets por persona** (429 `too_many_connections`), lectura máxima 512 B, cola de 64 frames: un cliente lento se **expulsa** en vez de frenar a los demás.
- Los eventos no llevan texto de mensajes ni datos de contacto; NOTIFY no se loguea.

## 5. Concurrencia y entrega
- `pg_notify` dentro de la transacción del cambio: se entrega en el commit y en orden de commit. Cada réplica escucha en una conexión propia (no del pool) y reparte a sus sockets.
- NOTIFY es «a lo sumo una vez»: si el listener pierde la conexión se reconecta con espera creciente (1 s → 30 s) y, al volver, envía `resync` a todos los sockets.
- Un reintento idempotente (mismo `client_message_id`) no publica nada.

## 6. Contratos
Ruta escrita a mano (un socket no tiene contrato JSON); `TestServedRoutesAreTheContract` la admite junto con el webhook. Variables: ninguna nueva. ADR-0041 (biblioteca `coder/websocket` y fanout por LISTEN/NOTIFY).

## 7. Datos
Sin tablas. Cambios en `conversations`: un puerto `Publisher` que anuncia creación/cambio de conversación y creación/cambio de entrega de mensaje.

## 8. Tests
Hub (empresa/inbox/admin, límite por persona, cliente lento); evento; e2e `TestRealtime_AuthorizedFanout` (401, 403 por Origin, ingesta → `conversation.created` + `message.created`, agente fuera del inbox y empresa ajena en silencio, alta en el inbox + reconexión, envío → `message.created` + `message.updated`, reintento sin evento) y `TestRealtime_LimitsConnectionsPerUser`.

## 9. Criterios de aceptación
- [x] Un mensaje entrante llega al administrador y no a quien no ve el inbox ni a otra empresa.
- [x] Un envío del agente produce `message.created` y, al entregarlo el job, `message.updated`.
- [x] Origen ajeno 403; sin sesión 401; 9.ª conexión 429.
- [x] El listener no consume una conexión del pool.

## 10. Riesgos conocidos
- A volumen alto NOTIFY puede ser el cuello de botella (todas las réplicas reciben todo): medirlo en 0016 y valorar Valkey.
- Hasta que el cliente (0015) trate `resync`, una pérdida de eventos se corrige al recargar.
