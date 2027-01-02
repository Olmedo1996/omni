# Reglas y webhooks de oportunidades: qué hace Chatwoot

Fecha: 2027-01-02. Chatwoot v4.21.0, parte comunitaria; solo comportamiento, no se copia código.

## Chatwoot
- No tiene embudo ni oportunidades (ver `sales-pipeline-chatwoot-libredesk.md`): una venta se sigue con etiquetas o atributos propios.
- Sus reglas escuchan conversación creada, conversación actualizada, conversación abierta, conversación resuelta y mensaje creado. No hay evento para «cambió la etiqueta» ni para «cambió un atributo», así que una venta marcada a mano no dispara nada por sí sola; la gente arma reglas sobre «conversación actualizada» que corren ante cualquier cambio.
- Sus webhooks mandan eventos de conversación, contacto, mensaje y escritura, y no filtran por bandeja en la parte comunitaria.
- Problema que se repite en sus foros: las reglas sobre «conversación actualizada» corren muchas veces por el mismo cambio y repiten notas o mensajes.

## libredesk (fork pdf3rn)
- Tampoco tiene oportunidades. Sus reglas escuchan eventos de conversación y sus webhooks, eventos de conversación y mensaje.

## Qué tomamos
- Un evento preciso, **Una oportunidad cambia de etapa**, en lugar de uno genérico: corre una vez por movimiento (ganar, perder y reabrir también son movimientos) y no por editar el título.
- La regla actúa sobre la conversación de la oportunidad con las mismas acciones de siempre (nota, etiquetas, asignar, mensaje…). Una oportunidad sin conversación no corre reglas; sus webhooks sí salen.
- Webhooks con un evento por cambio (creada, editada, movida, ganada, perdida, reabierta, borrada) y el mismo cuerpo firmado de los demás, con el nombre de la etapa y la moneda para que un CRM externo no tenga que preguntar.
