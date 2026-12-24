# Chatwoot: asistente de IA que responde a los clientes (Captain)

Fuente: la guía pública de Chatwoot (categoría Captain del centro de ayuda), leída el 2026-12-24. La lógica de Captain está en `enterprise/` y no se leyó: aquí solo hay comportamiento visible para el usuario.

## Qué hace
- Un **asistente** por inbox (un asistente puede atender varias). Campos: nombre, descripción (500 caracteres), nombre del producto; Captain solo contesta sobre ese producto.
- Responde con su base de conocimiento (documentos, páginas, PDF, FAQ). Lee los mensajes públicos anteriores de la conversación, también los de antes de conectarlo; nunca las notas privadas.
- **Guardrails** (qué no contestar), **guías de respuesta** (tono, largo) y **escenarios** (pasos para un caso, con herramientas enlazadas con @). La guía dice que los guardrails son instrucciones al modelo, no un filtro: reducen las respuestas fuera de tema pero no las impiden.
- **Traspaso**: cuando no sabe, ofrece pasar con el equipo y traspasa si el cliente acepta, con un mensaje configurable. Un agente puede asignar la conversación al asistente desde el selector de responsable; asignarla a una persona le quita el control.
- **Cuando el cliente deja de responder** (5 min a 24 h, 60 por defecto): «que Captain decida» (por defecto), «resolver siempre» o «esperar al cliente». Mensaje al resolver, activo por defecto.
- **Audiencia** (todos o condiciones sobre atributos del contacto) y **horario** (siempre, dentro o fuera del horario de la inbox). Se evalúan solo al crear o reabrir la conversación; una vez dentro, el asistente sigue hasta resolver o traspasar.
- **Playground** para probar sin guardar cambios, con detalle de qué reglas y herramientas usó. Cada respuesta gasta créditos.
- Extras: memorias del contacto, FAQ sugeridas desde conversaciones resueltas, citas de fuentes, herramientas HTTP propias.

## Problemas que la propia guía reconoce
- Responde a gente excluida si sus datos cambiaron después de empezar la conversación.
- Resuelve conversaciones demasiado pronto con «resolver siempre» y una espera corta.
- Se queda callado: solo contesta conversaciones en estado pendiente; si un agente contestó, una automatización asignó o se acabaron los créditos, no contesta y no avisa.
- Respuestas inventadas cuando falta conocimiento; páginas que no se pueden leer (login, 401/403, robots.txt).
- Traspasa de más cuando falta conocimiento o falla una herramienta.
- En instalaciones propias Captain es parte de la edición enterprise.

## Qué tomamos y qué cambiamos en omni
- Tomamos: traspaso con mensaje, solo mensajes públicos, horario de la inbox, «un agente que contesta toma el control», prueba antes de activar, costo por respuesta.
- Cambiamos: quién atiende con IA se decide con una **acción de automatización** (spec 0031), así audiencia, horario e inbox usan las condiciones que ya existen y no hay un segundo editor de condiciones (decisión de la spec 0040).
- Cambiamos: la IA nunca deja a un cliente sin respuesta en silencio. Sin presupuesto, con el proveedor caído o sin conocimiento suficiente, la conversación vuelve a la cola con una nota que dice por qué.
- Cambiamos: tope de respuestas de IA por conversación y traspaso cuando el cliente pide una persona, aunque no lo diga con la palabra exacta.
- Cambiamos: los enlaces de una respuesta solo pueden ser los que aparecen en las fuentes usadas; el resto se quita.
- Cambiamos: sin herramientas propias ni memorias en esta etapa (la guía muestra que son la fuente principal de fallos y de traspasos de más).
