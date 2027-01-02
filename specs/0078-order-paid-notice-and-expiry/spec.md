# 0078 · Aviso de pago a quien atiende y vencimiento de los links de pago

**Estado:** Approved · **Módulo dueño:** catalog (con notifications y conversations) · **Fecha:** 2027-01-02

## 1. Problema
La spec 0067 dejó dos cosas para después. Cuando un proveedor confirma un pago, nadie recibe un
aviso: la persona que atiende se entera solo si está mirando el hilo. Y el estado **Vencido** existe
pero nada lo pone: un link de pago viejo sigue abierto para siempre y el pedido queda **Enviado**.
La [investigación](../../docs/research/catalog-and-payment-links.md) resume qué hacen Chatwoot y
libredesk (ninguno tiene pedidos ni links de pago).

## 2. Objetivos / No objetivos
**Objetivos**
1. Un motivo de aviso nuevo, **Se pagó un pedido**, para quien tiene asignada la conversación.
2. Las horas que acepta pagos un link de proveedor, elegidas por la empresa (72 por defecto).
3. Un barrido cada minuto que vence los pedidos enviados cuya hora pasó: estado **Vencido**, línea
   en el hilo, webhook `order.expired` y cierre del link en el proveedor cuando se puede.

**No objetivos**
- Vencer links propios pegados a mano: omni no sabe hasta cuándo sirven.
- Recordar al cliente que el link está por vencer: es un mensaje al cliente, queda para después.
- Avisar a toda la bandeja cuando no hay persona asignada.

## 3. Actores, tenant y permisos
- Cambiar las horas: `catalog.manage`, como la moneda. Ver el vencimiento del pedido: quien ve pedidos.
- El aviso llega solo a la persona asignada, si tiene acceso a la bandeja y lo tiene activado.
- El barrido corre en el worker, empresa por empresa, con RLS.

## 4. Flujos
1. La admin deja 24 horas en **Vencimiento de los links de pago**.
2. Ana envía un pedido con Mercado Pago: el editor dice «El link de pago vence el…».
3. El cliente paga: Bob, asignado a la conversación, recibe «Se pagó un pedido».
4. Otro pedido no se paga: a las 24 horas queda **Vencido**, el hilo lo dice, sale `order.expired`
   y el link se cierra en Mercado Pago. Ana lo vuelve a enviar con un link nuevo.

## 5. Reglas
- `expires_at` = hora de envío + horas de la empresa, solo para métodos de proveedor; volver a
  borrador lo borra y cada envío lo calcula de nuevo. Cambiar las horas no toca lo ya enviado.
- Pagopar recibe la misma hora como fecha máxima de pago (antes, siete días fijos).
- Un aviso de pago del **último** link de un pedido vencido lo marca pagado: un proveedor que no
  cierra links (Bancard, Pagopar, dLocal Go) puede cobrar tarde y la plata está. Un link anterior
  sigue siendo `stale_link`.
- El aviso de pago no llega a quien lo marcó pagado a mano; no oculta ni lo oculta un mensaje nuevo
  (como asignado, mención, SLA y recordatorio). Por defecto: panel y push, sin correo.

## 6. Concurrencia e idempotencia
- El barrido toma los pedidos con `FOR UPDATE SKIP LOCKED` y los marca con
  `WHERE status = 'sent'`: un pago que llega a la vez gana o espera, nunca queda vencido y pagado.
- El cierre en el proveedor va después del commit y es de mejor esfuerzo, como al cambiar un pedido.
- Un solo barrido a la vez (trabajo único por estado).

## 7. Contratos
- `CatalogSettings.link_hours` (1–720; omitido en la entrada conserva el valor).
- `Order.expires_at` (fecha o null).
- `NotificationReason` y `NotificationPreferences.types` suman `order_paid`.
- `ConversationEvent.kind` suma `order_expired`; `WebhookEvent` suma `order.expired`.

## 8. Datos
Migración: `catalog_settings.link_hours`, `orders.expires_at` con índice parcial de los enviados,
y los `CHECK` de motivos de aviso y de eventos del hilo.

## 9. UX
- Tarjeta **Vencimiento de los links de pago** en Ajustes → Catálogo, con el número de horas.
- Editor del pedido: «El link de pago vence el…» o «venció el… Puedes enviarlo otra vez».
- Hilo: «Venció el link de pago del pedido #N». Campana: «Se pagó un pedido», con ícono de pago.
- Preferencias de avisos: la fila «Se paga un pedido de mis conversaciones».

## 10. Observabilidad y auditoría
Métrica `omni.catalog.orders_expired`. El cambio de horas entra en el registro de auditoría con el
de moneda.

## 11. Tests
- Dominio: Judge acepta el último link de un pedido vencido y rechaza uno viejo; horas válidas;
  destinatarios del aviso (asignado, no quien lo marcó, nadie sin asignado).
- Integración: horas por defecto, 0 rechazado, omitidas se conservan; `expires_at`; aviso a Bob y no
  a la admin; barrido que vence uno y deja otro, línea, link cerrado, segundo barrido sin cambios;
  pago tardío del último link marca pagado.
- Panel: tarjeta de horas, fila de preferencias.

## 12. Criterios de aceptación
- [ ] Dado un pedido pagado por el proveedor, la persona asignada recibe el aviso.
- [ ] Dado un link vencido, el pedido queda Vencido y se puede volver a enviar.
- [ ] Dado un pago tardío del último link, el pedido queda Pagado.

## 13. Rollout
Migración directa. Los pedidos enviados antes no tienen `expires_at` y no vencen solos.

## 14. Clarificaciones
- P: ¿Vencer también por el cliente (recordatorio antes)? → R: no por ahora; es un mensaje al cliente.
- P: ¿Qué hacer con un pago de un pedido vencido? → R: marcarlo pagado si es el último link; negarse
  dejaría plata cobrada sin pedido.
- P: ¿Avisar a la bandeja sin asignado? → R: no; el hilo ya muestra el pago en vivo.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- `catalog/app/expire.go` y el trabajo periódico `catalog.expire` cada minuto.
- El aviso sale del evento `order_paid` del hilo, como los de asignación.
- Para probar: [guía del catálogo](../../docs/guides/catalog/README.md), «Aviso de pago y vencimiento».
