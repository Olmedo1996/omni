# 0017 · Salud de conexión, diagnóstico de webhooks y replay

**Estado:** Implemented (parte 1; ver §9) · **Módulo dueño:** channels · **Depende de:** 0008, 0010, 0015 · **Fecha:** 2026-12-13

## 1. Problema
Hoy un administrador no puede saber si un canal "está vivo": si el proveedor deja de enviar webhooks o si los recibos fallan (`failed` tras 10 intentos, ~1 día), el recibo queda en la base de datos y nadie lo ve. Chatwoot tiene el mismo punto ciego (mensajes perdidos sin pantalla de diagnóstico, `docs/research/chatwoot-issues.md`). Un recibo fallido tampoco se puede reintentar sin tocar la base de datos.

## 2. Objetivos / No objetivos
- Objetivo: una pantalla de diagnóstico por bandeja (resumen de salud + lista de recibos sin contenido) y un replay seguro de recibos fallidos.
- No objetivos (ver §9): caducidad de tokens de proveedor, rotación del token de webhook y re-cifrado de credenciales (necesitan proveedores reales, 0018+); sondeo periódico `Verify`.

## 3. Permisos y visibilidad
Todo requiere `inboxes.manage` (administradores). El tenant sale de la sesión. La bandeja de la URL se resuelve dentro de la transacción del tenant; una bandeja de otra empresa responde 404 igual que una inexistente.

## 4. API
- `GET /api/v1/inboxes/{id}/webhooks?status=&cursor=&limit=` → `{ health, summary, items, next_cursor }`.
  - `summary` (ventana de 24 h): `pending`, `processed`, `discarded`, `failed` y `last_received_at` (último recibo, sin ventana).
  - `health`: `waiting` (nunca ha recibido nada), `failing` (hay `failed` en la ventana), `backlog` (hay `pending` de más de 15 min), `healthy` en otro caso.
  - `items`: `id, kind, status, outcome, provider_event_id, received_at, processed_at, replay_count`. **Nunca** el evento (contiene texto del contacto) ni credenciales.
  - Paginación por cursor (`received_at, id` descendente); `limit` 1–100 (50 por defecto); filtro `status` opcional.
- `POST /api/v1/inboxes/{id}/webhooks/{receipt_id}/replay` → 202 `{ id, status: "pending" }`. Solo recibos `failed`; otro estado → 409 `receipt_not_replayable`.

## 5. Replay: corrección bajo concurrencia
Una sola sentencia `UPDATE … SET status='pending', outcome=NULL, processed_at=NULL, replay_count=replay_count+1 WHERE … AND status='failed'` y, en la **misma transacción**, `InsertTx` del job `channels.process_receipt` (único por recibo mientras no termine). Dos clics simultáneos: uno cambia la fila, el otro ve 0 filas y recibe 409. El procesamiento sigue siendo idempotente (bloqueo `FOR UPDATE` del recibo, efecto y prueba en la misma transacción), así que repetir un recibo cuyo efecto ya existía no duplica el mensaje.

## 6. Datos
Migración nueva: `webhook_receipts.replay_count int NOT NULL DEFAULT 0` e índice `(tenant_id, connection_id, received_at DESC, id DESC)` para el listado y el resumen. RLS existente cubre la tabla.

## 7. Seguridad
- Sin contenido en la respuesta ni en logs. El `outcome` es un código fijo (`retries_exhausted`, `contact_blocked`…).
- Aislamiento: operaciones declaradas en `tests/isolation` (`listWebhookReceipts`, `replayWebhookReceipt`) con la prueba de otra empresa.
- Replay con auditoría: log estructurado `webhook.replayed` con ids, nunca payload.

## 8. Frontend
En el detalle de la bandeja, sección "Diagnóstico de webhooks": insignia de salud, contadores, tabla filtrable por estado con paginación "Cargar más" y botón "Reintentar" en recibos fallidos (con confirmación). Textos es/en.

## 9. Pendiente (parte 2, con 0018+)
Caducidad de tokens de proveedor y su aviso, rotación del token de webhook, re-cifrado de credenciales con `key_id` antiguo (job), `Verify` periódico. Requieren proveedores reales que expongan expiración. Se definen en la [spec 0023](../0023-connection-health/spec.md).

## 10. Cómo probarlo en local
Requisitos: Docker, Go, pnpm (ver `docs/guides/LOCAL_SETUP.md`).

1. `make dev` y abre http://localhost:5173 (entra como administrador).
2. **Ajustes → Bandejas → Nueva bandeja**, canal **Simulator**: cuenta `demo`, secreto de firma `demo-secret` (≥ 16 caracteres si el formulario lo pide). En la pestaña **Conexión** copia la URL del webhook.
3. Envía mensajes firmados (el script firma igual que el backend):
   `scripts/send-test-webhook.sh '<URL del webhook>' demo-secret ana "Hola"` → imprime `HTTP 200`. Repite 3 veces.
4. Pestaña **Webhooks**: estado **Funciona**, 3 procesados, y los recibos en la tabla (sin el texto del mensaje). La pantalla se refresca sola cada 15 s.
5. Fuerza un fallo (solo local): `docker compose exec postgres psql -U omni -c "UPDATE webhook_receipts SET status='failed', outcome='retries_exhausted' WHERE id=(SELECT id FROM webhook_receipts ORDER BY received_at DESC LIMIT 1)"` (ajusta usuario/base según tu `.env`).
6. En la pantalla: estado **Con fallos** y un botón **Reintentar** en esa fila. Púlsalo y confirma: vuelve a **Funciona** en segundos y la columna Reintentos marca 1. En **Conversaciones** el mensaje no está duplicado.
7. Como agente (no administrador) la pestaña **Webhooks** no aparece y la API responde 403.
8. Tests: `make check`; backend con Docker: `go test -tags=integration ./internal/bootstrap -run WebhookDiagnostics`; frontend: `pnpm --filter dashboard test -- inboxes`.
