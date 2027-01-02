# Respuestas predefinidas y macros: cómo probarlas en local

> Estado en omni: spec 0024. Sin flag: aparecen para todos los roles.

- **Respuestas predefinidas**: textos que se insertan en el composer escribiendo `/` y el atajo. Pueden usar variables (`{{contact.first_name}}`, `{{agent.name}}`…) que se completan con los datos de la conversación.
- **Macros**: varias acciones que se aplican de una vez sobre una conversación (enviar un mensaje, nota interna, añadir o quitar etiquetas, prioridad, equipo, asignar, resolver). Se aplican todas o ninguna.

Quién puede qué:
- **Administración y supervisión** crean y cambian las del equipo y las suyas.
- **Agentes** usan las del equipo y gestionan solo las suyas (personales).

Dónde está en omni:
- **Automatización e IA → Respuestas** y **Automatización e IA → Macros**.
- En una conversación: el botón **Respuestas** o `/` al principio de una línea del composer; la sección **Macros** del panel derecho; y la paleta de comandos (`Ctrl/⌘ + K`): «Aplicar macro: …» e «Insertar respuesta…».

## Paso 0 · Preparar una conversación

Necesitas una conversación en una bandeja de la que seas miembro. La forma más rápida es con WhatsApp falso:

1. En `.env`: `WHATSAPP_ENABLED=true` y `WHATSAPP_GRAPH_BASE_URL=http://127.0.0.1:9099`. En otra terminal: `make whatsapp-fake`.
2. `make dev` y entra con `dev@omni.local`.
3. Crea la bandeja de WhatsApp con los datos que imprime el fake y márcate como miembro ([WHATSAPP_CLOUD_API.md](../channels/WHATSAPP_CLOUD_API.md), paso 0).
4. Simula que escribe un contacto:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Carla Paz","text":"¿Cuándo llega mi pedido?"}'
   ```

Con Telegram falso sirve igual ([TELEGRAM.md](../channels/TELEGRAM.md), paso 0).

## Paso 1 · Una respuesta predefinida

1. **Automatización e IA → Respuestas → Nueva respuesta**.
2. Atajo `envio`, título «Envío en camino», texto: `Hola {{contact.first_name}}, tu pedido ya salió.` Usa **Insertar variable** para no escribirlas a mano. Abajo ves la vista previa con datos de ejemplo.
3. Guarda. Si pruebas otra con el mismo atajo, te dice que ya existe.
4. Abre la conversación, pulsa **Tomar y responder** y escribe `/env`. Aparece el menú: flechas para moverte, Enter o Tab para insertar, Esc para cerrar.
5. Con Enter se inserta «Hola Carla, tu pedido ya salió.». Envíalo y míralo en el fake: `curl localhost:9099/_fake/sent`.

Variable sin valor: crea otra con `Te escribimos a {{contact.email}}.` e insértala en una conversación cuyo contacto no tenga email. El composer avisa de lo que falta, deja `{{contact.email}}` en el texto y, si pulsas Enviar sin completarlo, pregunta antes: **Enviar igual** o **Seguir editando**.

## Paso 2 · Una macro

1. **Automatización e IA → Macros → Nueva macro**, nombre «Cerrar envío».
2. Acción 1 **Enviar mensaje**: `Te dejo el seguimiento, {{contact.first_name}}.`
3. **Añadir acción** → **Añadir etiquetas**: `envío`.
4. **Añadir acción** → cambia el tipo a **Resolver**. Resolver siempre se guarda al final aunque lo pongas antes.
5. Guarda.
6. En la conversación, panel derecho → **Macros → Cerrar envío**. La vista previa muestra cada paso con los datos reales («Enviar: Te dejo el seguimiento, Carla.»). Pulsa **Aplicar**: sale el mensaje, se pone la etiqueta y la conversación queda resuelta. En el panel ves «Macro aplicada: 3 acciones» con el detalle de cada paso. Quién la aplicó queda en los eventos de la conversación (`GET /api/v1/conversations/{id}/events`, tipo `macro_applied`); la pantalla todavía no muestra ese historial.

Probar lo que la protege:
- **Doble clic en Aplicar**: sale un solo mensaje.
- **No aplicable**: aplica la macro sobre la conversación ya resuelta. La vista previa dice «La conversación está resuelta; reábrela antes de enviar» y **Aplicar** queda desactivado. No se cambia nada.
- **La macro cambió**: abre la vista previa, edita la macro en otra pestaña y pulsa Aplicar en la primera. Avisa que cambió y muestra la versión nueva.
- **Agente**: entra como agente (invítalo desde **Miembros** y añádelo a la bandeja). Ve y usa las del equipo, pero solo puede crear, cambiar o borrar las suyas.

## Paso 3 · Tu firma (spec 0080)

1. **Mi perfil → Firma**: escribe «Ana Gómez», Enter, «Soporte · Acme». Deja **Agregarla de entrada en: Bandejas de email** y **Guardar firma**: «Firma guardada.».
2. Abre una conversación de una bandeja de email: el botón **Firmar** está marcado y la firma se ve en gris debajo del texto. Escribe una respuesta y envíala: el mensaje del hilo termina con una línea en blanco y la firma.
3. Abre una conversación de WhatsApp o del chat web: **Firmar** empieza sin marcar. Tócalo, envía, y el mensaje sale firmado; tócalo otra vez y el siguiente sale sin firma.
4. Cambia a **Nota**: el botón y la firma desaparecen; una nota nunca se firma.
5. En **Mi perfil**, cambia a **Todos los canales** y guarda: ahora empieza marcada en todas. Borra el texto y guarda: «Firma quitada.» y el botón ya no aparece.
6. Si trabajas en otra empresa, cámbiala desde el menú: allí empiezas sin firma.

## Lo que todavía no hace

- Las listas no se actualizan en vivo en otras pestañas: se refrescan en un minuto o al recargar.
- Las acciones masivas sobre varias conversaciones están en su propia guía: [../bulk/README.md](../bulk/README.md).
- La tabla no dice quién cambió cada respuesta por última vez.
- La firma no se agrega a los mensajes de macros, automatizaciones ni campañas.
