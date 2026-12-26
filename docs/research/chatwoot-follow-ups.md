# Chatwoot: seguimientos, posponer y reglas que esperan (para la spec 0052)

> Fuente: Chatwoot v4.21.0, código fuera de `enterprise/` (modelos `Conversation`, `AutomationRule`, `AutomationRulePendingExecution`, jobs `TriggerScheduledItemsJob`, `AutomationRules::TriggerPendingExecutionsJob` y `AutomationRules::ProcessPendingExecutionJob`, textos `automation.json`), leído el 2026-12-26. Solo comportamiento; no se copia código.

## Qué hace
- **Posponer (snooze)**: un agente pone la conversación en `snoozed` hasta una hora (`snoozed_until`) o «hasta la próxima respuesta» (sin hora). Un job cada minuto la reabre cuando llega la hora; un mensaje del cliente la reabre antes. Las opciones rápidas del menú son una hora, mañana, la semana que viene y una fecha a elegir.
- **No hay recordatorios ni tareas por conversación**: nada avisa a un agente a una hora concreta sin cambiar la conversación. Para «llamar al cliente el jueves» se pospone y se espera a que vuelva a la bandeja, sin nota ni dueño del aviso.
- **Reglas con espera** (`execution_delay`, de 10 minutos a 30 días, detrás de la función `delayed_automations` de la cuenta):
  - Una regla de `message_created` con espera arma una ejecución pendiente por conversación y «episodio»: si el mensaje es del cliente, el episodio es «esperando al agente» (se acaba cuando alguien del equipo responde); si es del agente, es «persiguiendo respuesta» (se acaba cuando el cliente escribe).
  - Una regla de conversación con espera se lee como «la conversación lleva N minutos en este estado»: el episodio es el momento del último cambio de estado.
  - Una fila única por regla, conversación y episodio impide duplicados; un mensaje más nuevo del mismo episodio mueve la hora.
  - Al vencer, un job reclama la fila, vuelve a calcular el episodio y las condiciones y, si siguen valiendo, ejecuta las acciones una sola vez. La fila pasa a `executing` antes de actuar y nunca se repite si el proceso muere ahí: prefiere perder un mensaje a mandarlo dos veces.
  - Las filas vencidas hace más de 3 días no se ejecutan (tras una caída); las terminadas se borran a los 30 días.
  - Con espera, la regla solo admite condiciones de estado y bandeja en los eventos de conversación, y ninguna de «atributo cambió».

## Problemas que vemos
1. **Sin recordatorios**: posponer cambia la conversación para todo el equipo y no deja una nota de qué había que hacer ni para quién.
2. **El episodio es implícito**: el administrador elige «mensaje creado» y una espera, y tiene que adivinar que eso significa «sin respuesta del equipo» o «el cliente no contestó» según el tipo de mensaje de la condición.
3. **Función oculta**: la espera depende de una marca de la cuenta; con la marca apagada las reglas quedan en pausa.
4. **Reglas sobre estado sin datos viejos**: las conversaciones anteriores a la función no tienen reloj de estado y no arman nada hasta su próximo cambio.

## Qué hace omni distinto (spec 0052)
- **Recordatorios por conversación**, de una persona (para sí o para otro miembro con acceso), con nota, hora y la opción «solo si el cliente no responde antes». Avisan por la campana, el correo y el push de la 0030, y se ven en la conversación y en «Mis recordatorios».
- **Posponer desde la conversación** para las personas (hoy solo lo hace una regla), con «hasta que el cliente responda».
- **Dos eventos de regla con nombre propio**: «Sin respuesta del equipo durante…» y «El cliente no responde durante…», con la espera dentro del evento. Mismas garantías que Chatwoot (una vez por episodio, se revisa al vencer, nada se repite si el proceso muere al actuar), sin marca oculta.
