# Automatizaciones y respuestas automáticas: cómo probarlo en local

> Estado en omni: spec 0031. Sin flag. Solo los administradores las ven y las cambian.

Qué trae:

- **Reglas** en **Automatización e IA → Reglas**: «cuando pasa X y se cumplen estas condiciones, hacer Y». Eventos: se crea una conversación, llega un mensaje del cliente, cambia la persona o el equipo asignado, se resuelve, se reabre.
- **Condiciones con tipo**: texto del mensaje (contiene alguna, no contiene ninguna, empieza con; sin importar mayúsculas ni tildes), archivos, bandeja, canal, estado, prioridad, etiquetas, asignada a, equipo, datos del contacto, horario de la bandeja y primera conversación del contacto. Se unen con «todas» o «alguna», con un nivel de grupos (hasta 20 condiciones).
- **Acciones**: las de las macros (mensaje, nota, etiquetas, prioridad, equipo, asignar, resolver) más quitar la asignación, asignación automática y posponer (por horas o hasta que abra la bandeja). Hasta 10.
- **Orden** de evaluación y «si actúa, no evaluar las siguientes». Duplicar, activar o desactivar y borrar.
- **Probar** una regla sin guardarla: cuántas de las últimas 100 conversaciones se cumplirían y cuáles (las 20 primeras). No cambia nada.
- **Historial** de cada regla (30 días): si actuó, si no se cumplió o si se cortó, y qué hizo cada acción.
- **Antibucles**: una regla nunca reacciona a lo que ella misma hizo, las cadenas de reglas se cortan en el nivel 3 y una regla actúa como máximo 5 veces por hora en la misma conversación.
- **Línea en la conversación**: «La regla “X” actuó en esta conversación», y los mensajes automáticos llevan la marca «Automático».
- **Horario y respuestas automáticas por bandeja** (pestaña **Horario** de cada bandeja): zona horaria, horario por día, mensaje de bienvenida (una vez por conversación) y mensaje fuera de horario (como máximo una vez por día y conversación, y no si alguien del equipo escribió en los últimos 5 minutos).

## Paso 0 · Preparar

1. `make dev` como siempre y entra con `dev@omni.local` (administrador de «Empresa demo»).
2. Necesitas una bandeja que reciba mensajes. Lo más rápido es WhatsApp con el Meta falso: sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y crea la bandeja. Con el simulador también funciona.
3. Las reglas se evalúan en el proceso de trabajos (cola `automations`). `make dev` ya lo levanta; si corres el backend a mano, usa `go run ./cmd/omni all`.

## Paso 1 · Una regla probada antes de activarla

1. **Automatización e IA → Reglas → Nueva regla**.
2. Nombre «Facturas», **Cuándo**: «Llega un mensaje del cliente».
3. **Agregar condición**: «Texto del mensaje» «contiene alguna de» `factura, comprobante`.
4. Acciones: «Agregar etiquetas» `facturacion` y «Cambiar prioridad» «Alta». Si tienes un equipo, agrega «Asignar equipo».
5. **Probar**: dice en cuántas de las últimas conversaciones se cumpliría. No cambió nada (míralo en la bandeja).
6. **Guardar**. La regla queda **desactivada**. Marca la casilla **Activa** de su fila.
7. El cliente escribe:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"Beto","text":"Necesito mi FÁCTURA de marzo"}'
   ```
   En la conversación aparecen la etiqueta y la prioridad, y la línea «La regla “Facturas” actuó en esta conversación».
8. Botón **Historial** de la regla: una fila «Actuó», con cada acción «hecho».
9. El cliente escribe «gracias»: el historial suma «No se cumplió».

## Paso 2 · Bienvenida y fuera de horario

1. **Ajustes → Bandejas → (tu bandeja) → Horario**.
2. Deja **Siempre abierta** marcado, escribe una bienvenida (`Hola {{contact.first_name}}, ya te leemos.`) y **Guardar**.
3. Escribe desde un número nuevo (cambia `from`): llega la bienvenida, con la marca «Automático» y «Bienvenida automática» como autor. Un segundo mensaje no la repite.
4. Desmarca **Siempre abierta**, pon hoy **Cerrado**, escribe un mensaje fuera de horario y guarda. Desde otro número nuevo: llegan la bienvenida y el mensaje fuera de horario. Otro mensaje el mismo día no repite el de fuera de horario.

## Paso 3 · Antibucles y orden

1. Crea «Asignar a mí»: «Llega un mensaje», acción «Asignar a una persona» (tú). Actívala.
2. Crea «Rebote»: «Cambia la persona o el equipo asignado», acciones «Agregar etiquetas» `revisar` y «Quitar la persona asignada». Actívala.
3. El cliente escribe. En el historial de «Rebote» verás una fila «Actuó» (nivel 1, por la asignación de la otra regla) y otra «Cortada: la causó ella misma» (por su propio «quitar asignación»). No hay bucle.
4. Escribe 7 mensajes seguidos en la misma conversación con una regla sin condiciones: actúa 5 veces y las otras 2 quedan «Cortada: ya actuó 5 veces esta hora».
5. Con dos reglas del mismo evento, marca «Si actúa, no evaluar las reglas siguientes» en la primera y ordénalas con las flechas: la segunda solo actúa cuando la primera no se cumple.

## Paso 4 · Posponer

1. Regla «Bajas»: mensaje con `cancelar` → «Posponer» 2 horas.
2. El cliente escribe «quiero cancelar»: la conversación pasa a «Pospuesta». Un mensaje nuevo del cliente la vuelve a abrir; si no, se abre sola cuando llega la hora (el trabajo revisa cada minuto).

## Paso 5 · Cierre automático

1. **Ajustes → Bandejas → (tu bandeja) → Horario**, recuadro **Cierre automático**.
2. Marca **Resolver solas las conversaciones sin actividad**, pon **1** **Horas**, escribe un mensaje de cierre
   (`Cerramos la conversación por falta de actividad. Escríbenos cuando quieras.`) y **Guardar**.
3. Para no esperar una hora, mueve la última actividad de dos conversaciones en la base local:

   ```sql
   -- la primera: nadie espera respuesta; la segunda: el cliente escribió último
   UPDATE conversations SET last_activity_at = now() - interval '2 hours', awaiting_reply_since = NULL WHERE number = 1;
   UPDATE conversations SET last_activity_at = now() - interval '2 hours', awaiting_reply_since = now() - interval '2 hours' WHERE number = 2;
   ```

4. El trabajo revisa cada 15 minutos y al arrancar el servidor. Para no esperar, reinícialo o encola uno:

   ```sql
   INSERT INTO river_job (kind, args, max_attempts) VALUES ('automations.auto_resolve', '{}', 1);
   ```

5. La conversación 1 queda **Resuelta**, con el mensaje de cierre (autor «Cierre automático») y la línea «El cierre
   automático resolvió la conversación». La 2 sigue abierta: el cliente espera respuesta.
6. Marca **Cerrar también las que esperan tu respuesta**, guarda y repite el paso 4: ahora se cierra la 2.
7. Con un atributo obligatorio para resolver vacío, o con un mensaje programado esperando salir (spec 0083), la conversación queda abierta.

## Qué no hace (todavía)

- Las acciones con correo, webhooks a terceros, reglas por hora del día sin evento, condiciones sobre atributos personalizados y SLA llegan con sus propias specs.
- La línea de la conversación dice qué regla actuó; el detalle de cada acción está en el historial de la regla.

## Problemas comunes

- **La regla no actúa**: ¿está activa? ¿El evento es el correcto? Mira su **Historial**: «No se cumplió» indica qué revisar en las condiciones. Una regla con «Revisar» nombra una bandeja, persona o equipo que ya no existe.
- **No llega la bienvenida**: solo la primera vez en cada conversación, y solo con un mensaje del cliente. Revisa que el texto no esté vacío.
- **El mensaje fuera de horario no sale**: si alguien del equipo escribió en los últimos 5 minutos, no se envía; y una vez por día por conversación.
