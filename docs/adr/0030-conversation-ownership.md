# ADR-0030 · Propiedad de la conversación y quién puede responder

**Estado:** Proposed (recomendación; pendiente de confirmar) · **Fecha:** 2026-11-23

## Decisión propuesta
- Cada conversación tiene **un dueño** (agente asignado) y opcionalmente **participantes** (pueden leer y escribir notas internas).
- Política por inbox `reply_policy`, por defecto **`assignee_only`**: solo el asignado responde al cliente.
- **Tomar** una conversación sin asignar: acción explícita "Tomar" (`UPDATE ... WHERE assignee_id IS NULL`): si otro la tomó antes, 409 y la UI muestra quién.
- **Traspaso**: el dueño la transfiere a otro agente o equipo con nota opcional; un supervisor/admin puede reasignar siempre. Ambos quedan auditados en el timeline.
- **Solicitar traspaso**: otro agente puede pedirla; el dueño acepta, o un supervisor decide.
- Si el dueño está offline más de X minutos (configurable), la conversación puede volver a la cola según la política de asignación (ADR futura de asignación automática).
- **Aviso de colisión** en tiempo real: quién está viendo o escribiendo (presencia en Valkey con TTL) y comprobación previa al envío (`last_seen_seq`).
- Alternativa configurable por inbox: `open` (cualquiera con acceso responde, con aviso de colisión) para equipos pequeños.

## Consecuencias
Evita respuestas dobles al cliente y deja claro quién es responsable. Ver `docs/plan/02 §3`.
