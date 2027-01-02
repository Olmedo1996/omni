# 0082 · Cierre automático de conversaciones sin actividad

**Estado:** Approved · **Módulo dueño:** automations (el ajuste y el trabajo); conversations (el cierre) · **Depende de:** 0031, 0053 · **Fecha:** 2027-01-02

## 1. Problema
Las conversaciones que nadie cierra se acumulan en «Abiertas»: el cliente dijo «gracias» y se fue, o dejó de
contestar. Hoy alguien tiene que resolverlas a mano. Chatwoot las cierra solas después de un tiempo sin actividad;
la [investigación](../../docs/research/chatwoot-automations.md#cierre-automático-spec-0082) resume cómo lo hace y
qué le falla. Diego eligió esta mejora primero de las cuatro previas al rediseño (2027-01-02).

## 2. Objetivos / No objetivos
**Objetivos**
1. Por bandeja: resolver las conversaciones abiertas sin actividad durante N horas (1 hora a 90 días).
2. Un mensaje de cierre opcional al contacto antes de resolver.
3. No dejar sin respuesta al contacto que espera: por defecto, una conversación en la que el contacto escribió
   último queda abierta. La bandeja puede elegir cerrarlas igual.
4. Respetar los atributos obligatorios para resolver (0053): si falta uno, la conversación queda abierta.
5. Lo que sigue a un cierre (encuesta CSAT, reglas «conversación resuelta», webhooks) pasa igual que con un cierre
   a mano.

**No objetivos**
- Etiquetar al cerrar (Chatwoot `auto_resolve_label`): una regla «conversación resuelta» ya lo hace.
- Cierre por horario de atención o por SLA.
- Cerrar conversaciones pospuestas: ya tienen su hora de vuelta.

## 3. Actores, tenant y permisos
- Solo admin cambia el ajuste, en la pestaña **Horario** de la bandeja (mismo permiso que el horario, 0031 §5.7).
- El trabajo es global: lista las empresas y actúa dentro de cada una con su `tenant_id`, bajo RLS.
- El cierre se registra como actor `automation` con etiqueta `auto_resolve` (sin regla).

## 4. Flujos
1. Admin marca **Resolver solas las conversaciones sin actividad**, elige «3 días», escribe el mensaje y guarda.
2. Cada 15 minutos el trabajo `automations.auto_resolve` busca, por bandeja con el ajuste, las conversaciones
   abiertas con `last_activity_at` anterior a ahora menos N horas, las más viejas primero, hasta 100 por bandeja.
3. Por cada una: bloquea la fila, vuelve a comprobar, manda el mensaje y la resuelve.
4. La línea de la conversación dice «El cierre automático resolvió la conversación»; el mensaje figura de
   «Cierre automático».

## 5. Reglas
1. `auto_resolve_hours` 0 = apagado; 1..2160 encendido. Fuera de rango: 422 `auto_resolve_hours out_of_range`.
2. Apagado no guarda mensaje ni la opción de esperas.
3. Sin `auto_resolve_waiting`, se saltan las conversaciones con `awaiting_reply_since` (el contacto espera).
4. Bajo el bloqueo se comprueba otra vez: abierta, sin actividad desde el corte y, si corresponde, sin espera. Un
   mensaje que llegó entre la búsqueda y el cierre la deja abierta.
5. Si falta un atributo obligatorio (0053), no se manda el mensaje ni se resuelve.
6. El mensaje usa el paso «enviar mensaje» de las reglas. Si el canal no lo acepta (ventana de 24 h de WhatsApp
   cerrada, canal sin envío), se resuelve igual sin mensaje.
7. Un mensaje de cierre por período sin actividad: su `client_message_id` nombra la conversación y la
   actividad que cierra.

## 6. Concurrencia e idempotencia
- Cada conversación se cierra en su propia transacción con `SELECT … FOR UPDATE`; dos trabajos a la vez no cierran
  dos veces (el segundo la ve resuelta).
- El trabajo no se reintenta (`MaxAttempts 1`): el siguiente llega en 15 minutos. Una conversación que falla no
  frena a las demás.
- El lote de 100 por bandeja y corrida, de la más vieja a la más nueva, reparte el primer encendido en varias
  corridas sin saturar el envío.

## 7. Contratos
- `InboxAutoReplies` suma `auto_resolve_hours` (entero 0..2160), `auto_resolve_message` (texto ≤1000) y
  `auto_resolve_waiting` (booleano), requeridos en la respuesta y el cuerpo de
  `GET/PUT /api/v1/inboxes/{id}/auto-replies`.

## 8. Datos
Migración `20270222100000_auto_resolve.sql`: tres columnas en `inbox_auto_replies` con sus CHECK
(`auto_resolve_hours` 1..2160 o NULL, mensaje 1..1000 o NULL, `auto_resolve_waiting` por defecto `false`).

## 9. UX
Recuadro **Cierre automático** al final de la pestaña **Horario**: casilla, cantidad y unidad (horas o días),
mensaje de cierre y casilla **Cerrar también las que esperan tu respuesta**, con su explicación. Las horas que son
días enteros se muestran en días.

## 10. Observabilidad y auditoría
- Métrica `omni.auto_resolve.resolved`.
- Un cierre que falla deja un aviso con el id de la conversación, nunca el texto.
- El evento `resolved` de la conversación lleva actor `automation` y etiqueta `auto_resolve`.
- Guardar el ajuste queda en la auditoría como el resto del horario.

## 11. Tests
- Dominio: rango, apagado sin mensaje.
- Integración `TestAutoResolve_ClosesIdleConversations`: cierra la inactiva con su mensaje; deja la que espera y la
  reciente; una segunda corrida no repite; con «esperas» cierra la que espera; un atributo obligatorio vacío la
  deja abierta; apagado no cierra nada.
- Web: formulario (días, rango, apagado) y conversión horas/días.

## 12. Criterios de aceptación
Los del §11 en verde; `make check` en verde; el trabajo declarado como `SystemJob` en la prueba de aislamiento.

## 13. Rollout
Apagado en todas las bandejas. Se enciende por bandeja.

## 14. Clarificaciones
- Por bandeja y no por empresa: una bandeja de ventas y una de soporte piden tiempos distintos.
- Por defecto no cierra si el contacto espera: es el error más común de Chatwoot (cierra conversaciones sin
  contestar).

## 15. Preguntas abiertas
Ninguna: decididas con la mejor opción según la regla de Diego de seguir sin preguntar entre partes.

## 16. Notas de implementación
- `conversations.AutoResolveDue` y `AutoResolve` exigen el contexto de automatización (`WithAutomation`).
- Un paso de mensaje rechazado por el canal se ignora con `stepProblem`, igual que en las reglas.
