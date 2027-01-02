# Chatwoot y las reglas por el tono del cliente

Investigación para la spec [0075](../../specs/0075-tone-rules/spec.md). Chatwoot v4.21.0, solo código fuera
de `enterprise/`.

## Qué tiene Chatwoot

- **Condición «Captain» en las reglas** (`Captain::AutomationConditionService`, operadores `detects` y
  `does_not_detect`): el administrador escribe una descripción libre («el cliente está enojado») y, cada vez
  que la regla se evalúa, Chatwoot le pregunta a su modelo si la descripción aplica a la conversación. Umbral
  0,5 y hasta unos 2.000 tokens de contexto por pregunta.
- La tabla de mensajes tiene una columna `sentiment` (jsonb) que ninguna regla ni informe usa.
- No hay evento de regla para «cambió el tono»: la condición Captain se evalúa solo cuando llega un mensaje o
  pasa otro evento.

## Problemas que evitamos

- **Un llamado a la IA por regla y por evento.** Con tres reglas que preguntan por el enojo y diez mensajes,
  Chatwoot hace hasta treinta llamados, y cada uno cuesta y tarda. Omni ya lee el tono una vez por tanda de
  mensajes (spec 0058) y las reglas leen ese resultado guardado: cero llamados nuevos.
- **Respuestas que cambian.** Con una descripción libre el mismo texto puede dar sí en una regla y no en otra.
  En omni el tono es un valor cerrado (positivo, neutral, molesto, urgente) que se ve en la conversación, así
  que el agente sabe por qué actuó la regla.
- **Un error que no se ve.** Si el modelo falla, la condición Captain queda como no cumplida y el error solo
  va al rastreador. En omni la regla no depende de una llamada en el momento.

## Qué tomamos

- Poder reaccionar al estado de ánimo del cliente desde las reglas, con las acciones que ya existen
  (etiquetar, asignar a un equipo, avisar con una nota).
