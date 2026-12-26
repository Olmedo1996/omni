# Messenger e Instagram (spec 0051)

Las bandejas de Messenger reciben los mensajes de una página de Facebook; las de Instagram,
los mensajes directos de una cuenta profesional. Las dos usan la app de Meta de tu empresa.
La instalación las activa con `MESSENGER_ENABLED=true` e `INSTAGRAM_ENABLED=true`.

## Probarlo en local, sin app de Meta

0. En `.env`:

   ```
   MESSENGER_ENABLED=true
   INSTAGRAM_ENABLED=true
   META_GRAPH_BASE_URL=http://127.0.0.1:9094
   INSTAGRAM_GRAPH_BASE_URL=http://127.0.0.1:9094
   ```

1. En otra terminal, `make meta-fake`. Muestra los datos para crear las bandejas (ID de la
   página o de la cuenta, token y clave secreta) y los dos contactos que conoce.
2. Levanta omni (`make dev`), entra y ve a **Ajustes → Bandejas → Nueva bandeja → Messenger**.
   Pega el ID de la página, el token y la clave secreta. Omni los comprueba con Meta y suscribe
   la app a los mensajes de la página.
3. En la pestaña **Conexión** copia la **URL del webhook** y dásela al Meta falso:

   ```
   curl -X POST localhost:9094/_fake/webhook -d '{"channel":"messenger","url":"<URL del webhook>"}'
   ```

4. Escribe como cliente:

   ```
   curl -X POST localhost:9094/_fake/inbound -d '{"channel":"messenger","from":"7100000001","text":"Hola"}'
   curl -X POST localhost:9094/_fake/inbound -d '{"channel":"messenger","from":"7100000001","file":"image"}'
   ```

   La conversación aparece en la bandeja. Unos segundos después el contacto pasa a llamarse
   «Ana Ruiz»: omni leyó su nombre en Meta.
5. Responde desde omni. `curl localhost:9094/_fake/sent` muestra lo que recibió Meta; el Meta
   falso contesta con el aviso de entrega y el mensaje pasa a «Entregado». Puedes adjuntar una
   imagen o un PDF.
6. Lo que el equipo responde desde la app de Meta (Meta Business Suite, el celular) también
   aparece en omni, marcado «Desde la app de Meta», sin abrir la ventana ni contar como respuesta
   del equipo en los informes:

   ```
   curl -X POST localhost:9094/_fake/echo -d '{"channel":"messenger","to":"7100000001","text":"Te escribo desde el celular"}'
   ```

   Si el cliente borra un mensaje, el mensaje queda en la conversación sin su texto, con el aviso
   «El contacto borró este mensaje» (usa el `mid` que devolvió `/_fake/inbound`):

   ```
   curl -X POST localhost:9094/_fake/delete -d '{"channel":"messenger","from":"7100000001","mid":"<mid>"}'
   ```

7. Repite con **Instagram** (ID de la cuenta, `"channel":"instagram"`, contacto `7200000001`).
   En Instagram los mensajes tienen hasta 1000 bytes y aún no se envían archivos.
8. Agente humano: en **Ajustes → Bandejas → (la bandeja) → General**, marca «Responder hasta 7
   días después del último mensaje (agente humano)». Pasadas 24 horas, el composer dice «Ventana
   de agente humano hasta …» y lo que escribe una persona sale con la etiqueta `HUMAN_AGENT` de
   Meta (en `/_fake/sent` se ve `Tag: HUMAN_AGENT`). Las reglas y el asistente siguen con 24 h.
   Para probarlo sin esperar un día, adelanta la hora del último mensaje del cliente:

   ```
   psql "$DATABASE_URL" -c "UPDATE contact_identities SET last_inbound_at = now() - interval '2 days' WHERE external_id = '7100000001'"
   ```

9. Reacciones en Instagram: un corazón sobre un mensaje del cliente le llega a Instagram (es la
   única reacción que acepta su API). En Messenger las reacciones quedan solo para el equipo.
10. Ventana de 24 h: pasado un día desde el último mensaje del cliente, el composer avisa que la
   ventana está cerrada y omni no deja enviar texto.

## Con una app de Meta real

1. En [developers.facebook.com](https://developers.facebook.com) crea una app de tipo Empresa y
   agrega los productos **Messenger** y, para Instagram, **Instagram** (API con inicio de sesión
   de Instagram).
2. **Messenger:** en Messenger → Configuración de la API, conecta la página y genera el **token
   de la página**. El ID de la página está en la página, en Información. La **clave secreta de
   la app** está en Configuración de la app → Básica.
3. **Instagram:** en Instagram → Configuración de la API con inicio de sesión de Instagram,
   agrega la cuenta profesional y genera su **token** (de larga duración, 60 días; omni lo
   renueva cada semana). El ID de la cuenta aparece junto a ella.
4. Crea la bandeja en omni con esos datos y copia la **URL del webhook** y el **token de
   verificación** de la pestaña Conexión.
5. En la app de Meta, en la configuración de webhooks de Messenger (objeto `page`) o de
   Instagram (objeto `instagram`), pega la URL y el token de verificación y suscribe los campos
   `messages`, `message_echoes`, `message_deliveries`, `message_reads`, `message_reactions` y
   `messaging_postbacks` (Instagram: `messages`, `message_reactions`, `messaging_seen`,
   `messaging_postbacks`). Omni ya suscribió la app a la página o cuenta al crear la bandeja.
6. La URL del webhook necesita HTTPS público (`PUBLIC_BASE_URL`); en local usa `make tunnel`.
7. Para hablar con personas que no son de prueba, Meta pide la revisión de la app (App Review)
   con los permisos `pages_messaging` (Messenger) e `instagram_business_manage_messages`
   (Instagram). Para la etiqueta de agente humano, pide también el permiso «Human Agent».

## Qué queda para la próxima entrega

- Las lecturas de Messenger (llegan como «leído hasta esta hora») y los archivos salientes en
  Instagram (Meta los pide por un enlace público).
