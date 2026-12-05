# ADR-0030 · Propiedad de la conversación y quién puede responder

**Estado:** Accepted (Diego, 2026-12-05; por defecto abierta, como Chatwoot) · **Fecha:** 2026-11-23

## Decisión
- Cada conversación tiene **un dueño** (agente asignado) y opcionalmente **participantes** (pueden leer y escribir notas internas).
- Política por inbox `reply_policy`, por defecto **`open`** (como Chatwoot): cualquier agente con acceso al inbox responde, con aviso de colisión. Opción **`assignee_only`** por inbox para equipos grandes: solo el asignado responde al cliente.
- **Tomar** una conversación sin asignar: acción explícita "Tomar" (`UPDATE ... WHERE assignee_id IS NULL`): si otro la tomó antes, 409 y la UI muestra quién.
- **Traspaso**: el dueño la transfiere a otro agente o equipo con nota opcional; un supervisor/admin puede reasignar siempre. Ambos quedan auditados en el timeline.
- **Solicitar traspaso**: otro agente puede pedirla; el dueño acepta, o un supervisor decide.
- Si el dueño está offline más de X minutos (configurable), la conversación puede volver a la cola según la política de asignación (ADR futura de asignación automática).
- **Aviso de colisión** en tiempo real: quién está viendo o escribiendo (presencia en Valkey con TTL) y comprobación previa al envío (`last_seen_seq`).

## Comparación con Chatwoot (v4.11.2-1416, rama develop)
En Chatwoot cualquier agente con acceso al inbox o al equipo ve la conversación y puede responder aunque tenga otro asignado (`app/policies/conversation_policy.rb`); no hay acción "Tomar" protegida contra carreras. omni mantiene ese comportamiento por defecto y añade lo que falta: "Tomar" atómico, aviso de colisión antes de enviar y el modo `assignee_only` opcional.

## Consecuencias
Evita respuestas dobles al cliente y deja claro quién es responsable. Ver `docs/plan/02 §3`.
