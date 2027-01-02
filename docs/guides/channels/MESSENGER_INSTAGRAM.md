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
   En Instagram los mensajes tienen hasta 1000 bytes.
   **Archivos a Instagram (spec 0074):** adjunta un PDF o una foto JPG o PNG y envía. Omni le da
   a Instagram un enlace firmado que dura 15 minutos y el Meta falso descarga el archivo desde
   ese enlace, como hace Meta. `curl localhost:9094/_fake/sent` muestra el envío con su tipo y su
   tamaño; el texto llega después del archivo. Instagram no toma GIF, WebP ni documentos que
   no sean PDF: al enviar uno, omni lo dice y no manda nada. Con una app real, omni necesita una dirección
   pública (`APP_PUBLIC_URL` con HTTPS, o `make tunnel`) para que Meta llegue al enlace.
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
11. Leído en Messenger (spec 0081): Messenger no dice qué mensaje se leyó sino «leído hasta esta
   hora». Responde dos veces desde omni y después marca la conversación como leída por el cliente:

   ```
   curl -X POST localhost:9094/_fake/read -d '{"from":"7100000001"}'
   ```

   Los dos mensajes pasan a «Leído» a la vez. Un mensaje que envíes después queda «Entregado»
   hasta la próxima lectura. Los mensajes de otro contacto no cambian.

## Comentarios de las publicaciones (spec 0061)

Los comentarios que dejan los clientes en las publicaciones de la página de Facebook o de la
cuenta de Instagram pueden entrar a omni, en la conversación de siempre de esa persona.

1. En **Ajustes → Bandejas → (la bandeja) → General**, marca «Recibir comentarios de las
   publicaciones» y guarda. Viene apagado: sin esto, omni descarta los comentarios sin guardar nada.
2. Con el Meta falso levantado, comenta como cliente:

   ```
   curl -X POST localhost:9094/_fake/comment -d '{"channel":"messenger","from":"7100000001","text":"¿Cuánto sale?"}'
   ```

   En la conversación de Ana aparece el comentario con «Comentó en una publicación» y el enlace
   «Ver publicación». Un comentario no abre la ventana de 24 h: el composer sigue cerrado si Ana
   nunca escribió por mensaje directo.
3. Debajo del comentario:
   - **Responder en público**: la respuesta sale en la publicación y queda en omni como
     «Respuesta pública».
   - **Responder por privado**: le llega a Ana un mensaje directo. Meta permite uno solo por
     comentario y dentro de los 7 días; omni muestra «Queda 1 respuesta privada, hasta el …» y,
     después de usarla, ya no ofrece el botón. Si Ana contesta ese mensaje, su respuesta entra en
     la misma conversación.
   - **Ocultar** / **Mostrar**: el comentario se oculta en la red social; en omni queda marcado.
4. `curl localhost:9094/_fake/comments` muestra lo que omni hizo (respuestas y ocultados) y
   `curl localhost:9094/_fake/sent` el mensaje privado.
5. Repite con `"channel":"instagram"` y el contacto `7200000001`.

Qué no hace, a propósito:

- Las reglas automáticas, el asistente de IA y la encuesta de satisfacción no actúan sobre
  comentarios: los responde una persona.
- Los comentarios que escribe la propia página (desde la app de Meta) no se guardan en omni, porque
  Meta no dice a qué comentario responden. Los que manda omni ya quedan en la conversación.
- Un comentario que llegó mientras la opción estaba apagada no se recupera al encenderla.

Con una app de Meta real hacen falta los permisos `pages_manage_engagement`,
`pages_read_user_content` (Facebook) e `instagram_manage_comments` (Instagram), y omni suscribe los
campos `feed` y `comments` al conectar la bandeja. Las bandejas que ya estaban conectadas se
suscriben de nuevo al reconectarlas.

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
