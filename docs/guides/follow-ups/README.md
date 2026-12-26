# Seguimientos: recordatorios y posponer. Cómo probarlo en local

> Estado en omni: spec 0052, primera parte. Sin flag. Las reglas que esperan («Sin respuesta del equipo», «El cliente no responde») llegan en la segunda parte.

Qué trae:

- **Recordatorios por conversación**: en el panel derecho, sección **Recordatorios → Recordarme**. Eliges cuándo (en 1 hora, en 3 horas, mañana a las 9, el lunes a las 9 u otra fecha), una nota que el cliente nunca ve, para quién (tú u otra persona que vea la conversación) y si solo debe avisar cuando el cliente no responde antes.
- **El aviso**: a la hora llega a la campana («Tienes un recordatorio»), al correo y al push según **Ajustes → Avisos → Llega la hora de uno de mis recordatorios**. La conversación no cambia.
- **Mis recordatorios**: en la barra lateral, con pestañas Pendientes, Vencidos y Hechos, cada uno con su conversación.
- **Posponer**: en la cabecera de la conversación, durante 1 o 3 horas, hasta mañana o el lunes a las 9, hasta que el cliente responda, o hasta una fecha. «Volver a abrir ahora» la saca antes.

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

## Qué mirar si algo falla

- Sin aviso tras adelantar la hora: revisa que el worker esté corriendo (el job `notifications.reminders` corre cada 30 segundos) y que la persona tenga activado «Llega la hora de uno de mis recordatorios» en Ajustes → Avisos.
- «Esa persona no ve esta conversación»: la persona elegida no es miembro de la bandeja ni administradora.
