# Seguimientos: recordatorios y posponer. Cómo probarlo en local

> Estado en omni: spec 0052 completa. Sin flag.

Qué trae:

- **Recordatorios por conversación**: en el panel derecho, sección **Recordatorios → Recordarme**. Eliges cuándo (en 1 hora, en 3 horas, mañana a las 9, el lunes a las 9 u otra fecha), una nota que el cliente nunca ve, para quién (tú u otra persona que vea la conversación) y si solo debe avisar cuando el cliente no responde antes.
- **El aviso**: a la hora llega a la campana («Tienes un recordatorio»), al correo y al push según **Ajustes → Avisos → Llega la hora de uno de mis recordatorios**. La conversación no cambia.
- **Mis recordatorios**: en la barra lateral, con pestañas Pendientes, Vencidos y Hechos, cada uno con su conversación.
- **Posponer**: en la cabecera de la conversación, durante 1 o 3 horas, hasta mañana o el lunes a las 9, hasta que el cliente responda, o hasta una fecha. «Volver a abrir ahora» la saca antes.
- **Mensajes programados** (spec 0083): en el editor, **Programar envío** deja escrita una respuesta que sale sola a la hora elegida, a tu nombre.
- **Reglas que esperan**: en **Automatización e IA → Reglas**, dos eventos nuevos, «Sin respuesta del equipo durante…» y «El cliente no responde durante…», con una espera de 10 minutos a 30 días. La regla actúa una vez por episodio y solo si al vencer sigue sin respuesta.

## Paso 0 · Preparar

1. `make dev` como siempre y entra con `dev@omni.local`.
2. Necesitas una conversación. Lo más rápido es el canal de prueba de WhatsApp: sigue el [paso 0 de su guía](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y haz que el cliente escriba:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","text":"Hola"}'
   ```
3. Para ver los correos sin esperar 5 minutos, pon `NOTIFY_EMAIL_DELAY=10s` en el `.env` y reinicia el backend. Llegan a Mailpit: http://localhost:8025.

## Paso 1 · Un recordatorio para ti

1. Abre la conversación de Beto. En el panel derecho, **Recordatorios → Recordarme**.
2. Elige **Otra fecha** y pon una hora dentro de 6 minutos. Escribe la nota «Enviar el presupuesto» y **Guardar**.
3. El recordatorio aparece en el panel y en **Mis recordatorios → Pendientes**.
4. Para no esperar, adelántalo desde la base:
   ```bash
   psql "$DATABASE_URL" -c "UPDATE reminders SET due_at = now() WHERE status = 'pending'"
   ```
   En menos de 30 segundos la campana muestra **«Tienes un recordatorio»**; el clic abre la conversación. Pasa a **Vencidos** en Mis recordatorios y la conversación sigue igual.
5. Márcalo **Hecho** (en el panel o en Mis recordatorios) y míralo en **Hechos**. **Cambiar hora** lo vuelve a dejar pendiente.

## Paso 2 · Solo si el cliente no responde

1. **Recordarme → En 1 hora**, marca **Solo si el cliente no responde antes** y guarda.
2. El cliente escribe:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550000","name":"Beto","text":"¿Me pasás el precio?"}'
   ```
3. Adelántalo como en el paso 1. Esta vez no hay aviso: en el panel figura **«Cancelado: el cliente respondió»**.

## Paso 3 · Para otra persona

1. En **Ajustes → Miembros**, invita a un agente (el enlace llega a Mailpit), ábrelo en otra ventana y añádelo a la bandeja.
2. En la conversación, **Recordarme**, elige al agente en **Para** y guarda. En tu panel dice «Para (su nombre)».
3. Adelántalo como en el paso 1: el aviso le llega al agente, no a ti.

## Paso 4 · Posponer

1. En la cabecera, **Posponer → Hasta que el cliente responda**. La conversación pasa a **Pospuesta** y debajo del nombre dice «Pospuesta hasta que el cliente responda».
2. El cliente escribe: vuelve a **Abierta** sola.
3. **Posponer → Elegir fecha y hora…**, pon mañana a las 10 y **Posponer**. Dice «Pospuesta hasta …».
4. **Posponer → Volver a abrir ahora**: vuelve a **Abierta**.

## Paso 5 · Reglas que esperan

1. **Automatización e IA → Reglas → Nueva regla**. Nombre «Seguimiento», **Cuándo: El cliente no responde durante…**, **Durante** 1 y **Unidad** Días. Acción **Enviar mensaje**: «¿Pudiste ver el presupuesto?». Guarda y actívala.
2. En la conversación de Beto, responde algo (por ejemplo «Te paso el presupuesto»). La espera queda armada:
   ```bash
   psql "$DATABASE_URL" -c "SELECT kind, status, due_at FROM automation_waits ORDER BY created_at DESC LIMIT 3"
   ```
3. Para no esperar un día, adelántala:
   ```bash
   psql "$DATABASE_URL" -c "UPDATE automation_waits SET due_at = now() WHERE status = 'pending'"
   ```
   En menos de 30 segundos llega a Beto «¿Pudiste ver el presupuesto?», escrito por la regla, y la espera pasa a `executed`.
4. Vuelve a responder, haz que el cliente escriba antes de adelantarla (el `curl` del paso 2) y adelántala: esta vez no se envía nada y la espera queda `skipped` con `episode_moved`.
5. Prueba «Sin respuesta del equipo durante…» con 30 minutos y la acción **Agregar etiquetas** `sin-respuesta`: el cliente escribe, nadie responde, la adelantas y la conversación recibe la etiqueta.

## Paso 6 · Un mensaje programado

1. En la conversación de Beto escribe «¿Pudiste ver el presupuesto?» y toca el botón del calendario con reloj (**Programar envío**) junto a **Enviar**.
2. Elige **En 1 hora** y **Programar**. El editor queda vacío y sobre él aparece «Se envía el … · lo programó tú», con **Editar** y **Cancelar envío**.
3. Para no esperar, adelántalo desde la base; el trabajo revisa cada 30 segundos:
   ```bash
   psql "$DATABASE_URL" -c "UPDATE scheduled_messages SET send_at = now() WHERE status = 'pending'"
   ```
4. El mensaje aparece en la conversación como tuyo y le llega a Beto.
5. Programa otro y haz que Beto escriba antes de que salga (el `curl` del paso 0). Al adelantarlo, queda «No se envió: el contacto escribió antes». **Quitar** lo saca de la lista.
6. Si al programar desmarcas **No enviarlo si el contacto escribe antes**, sale igual aunque Beto haya escrito.

## Qué mirar si algo falla

- Sin aviso tras adelantar la hora: revisa que el worker esté corriendo (el job `notifications.reminders` corre cada 30 segundos) y que la persona tenga activado «Llega la hora de uno de mis recordatorios» en Ajustes → Avisos.
- «Esa persona no ve esta conversación»: la persona elegida no es miembro de la bandeja ni administradora.
- Una regla que espera no actúa: mira `skip_reason` en `automation_waits`. `episode_moved` es que alguien respondió antes; `resolved`, que la conversación estaba resuelta; `rule_changed`, que la regla se desactivó o cambió su espera; `expired`, que venció hace más de 3 días (por ejemplo, con el servidor apagado).
