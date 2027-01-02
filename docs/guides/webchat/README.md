# Chat web: cómo probarlo en local

> Estado en omni: spec 0028. Sin flag. La API sirve el chat web desde `WIDGET_PUBLIC_URL`, que en desarrollo vale `http://localhost:5174` sin configurar nada.

El chat web es una burbuja que tu sitio muestra con un `<script>`. Al abrirla, el visitante escribe sin cuenta y la conversación llega a la bandeja como cualquier otra:

- **Origen propio**: el script, la página del iframe y su API se sirven desde otro host (`widget.<dominio>` en producción, el puerto 5174 en local), nunca desde el del dashboard.
- **Visitante anónimo** hasta que deja su email o tu sitio lo identifica con una firma (`Omni.setUser`). Con firma, ve su conversación desde cualquier navegador.
- **Tiempo real**: el visitante ve la respuesta al instante y quién del equipo está escribiendo; el agente ve «El visitante está escribiendo…» (nunca el texto) y si el visitante tiene el chat abierto.
- **Aviso por email**: si el agente responde y el visitante no tiene el chat abierto, pasados 2 minutos le llega un email con la respuesta (solo si dejó su email).

## Paso 0 · Levantar todo

1. `make dev`. Ahora arranca también el servidor del widget en http://localhost:5174 (junto al dashboard en :5173 y la API en :8080). Si ya tenías el dashboard corriendo aparte: `pnpm -C web --filter @omni/widget dev`.
2. Comprueba que responde: http://localhost:5174/widget/sdk.js debe mostrar JavaScript.
3. Entra con `dev@omni.local`.

## Paso 1 · Crear la bandeja

1. **Ajustes → Bandejas → Nueva bandeja → Chat web**.
2. Solo pide la **Dirección del sitio**. Para la prueba: `http://127.0.0.1:8090`. La clave pública y el secreto de identidad los crea omni.
3. Nombre, miembros (márcate a ti) y **Crear bandeja**.
4. En la pestaña **Asignación**, desmarca «Asignar conversaciones automáticamente» si quieres tomarlas a mano.

Las pestañas propias del chat web:

- **Apariencia**: color, título y texto de bienvenida, tiempo de respuesta, posición e idioma. La vista previa cambia mientras escribes.
- **Formulario previo**: pedir nombre, email y teléfono antes de empezar (cada uno: no pedir, opcional u obligatorio).
- **Seguridad**: sitios permitidos (vacío = cualquiera) y «Exigir visitantes identificados».
- **Instalación**: el código para pegar, la clave pública y el secreto de identidad con **Mostrar** y **Rotar**.

## Paso 2 · Un sitio de prueba

1. Pestaña **Instalación** → copia el **Código del widget**.
2. Crea una carpeta con un `index.html` y pega el código antes de `</body>`:
   ```html
   <!doctype html>
   <html lang="es">
     <body>
       <h1>Mi tienda</h1>
       <!-- aquí el código del widget -->
     </body>
   </html>
   ```
3. Sírvela en otro origen: `python3 -m http.server 8090 --bind 127.0.0.1` dentro de esa carpeta.
4. Abre http://127.0.0.1:8090 **en una ventana privada** (así el visitante no comparte nada con tu sesión de agente). Aparece la burbuja abajo a la derecha.

## Paso 3 · Conversar

1. En el sitio, abre la burbuja → **Empezar conversación** y escribe «Hola». Enter envía.
2. En la bandeja aparece la conversación. En el panel de la derecha, **Información** muestra la **Página** (`http://127.0.0.1:8090/`) y el **Navegador**.
3. Escribe algo en el widget sin enviarlo: en la conversación aparece «El visitante está escribiendo…», sin el texto.
4. Responde desde la bandeja: el visitante lo ve al instante, y mientras escribes ve que alguien del equipo está escribiendo (con tu nombre si ya le respondiste antes). Las notas internas nunca se anuncian.
5. Cierra la pestaña del sitio y espera unos 3 minutos: la conversación dice «El visitante no tiene el chat abierto. Verá tu respuesta cuando vuelva al sitio.»
6. Al volver a abrir el sitio, la conversación sigue ahí (el visitante guarda su sesión en el sitio) y tus mensajes quedan como **Leído** al abrir el chat.

## Paso 4 · Email del visitante

1. Con **Apariencia → «Pedir un email después del primer mensaje»** marcado (viene así), un visitante nuevo ve tras su primer mensaje la tarjeta «Déjanos tu email para avisarte cuando respondamos». Déjale un email.
2. Cierra la pestaña del sitio y responde desde la bandeja.
3. Pasados 2 minutos llega el aviso a Mailpit (http://localhost:8025). Si el visitante vuelve antes, no se envía.

## Paso 5 · Formulario previo y sitios permitidos

- **Formulario previo**: marca «Pedir datos antes de empezar» y guarda. Con un visitante nuevo (otra ventana privada), el widget pide nombre (opcional) y email (obligatorio) antes del chat. El contacto llega con esos datos.
- **Sitios permitidos**: en **Seguridad** escribe `tienda.ejemplo.com` y guarda. Recarga http://127.0.0.1:8090: la burbuja ya no aparece. Escribe `127.0.0.1` y vuelve a aparecer.

## Paso 6 · Visitantes identificados (opcional)

Para sitios con usuarios propios: tu servidor firma el id del usuario con el secreto y la página llama a `Omni.setUser`.

1. **Instalación → Mostrar** el secreto de identidad y cópialo.
2. Calcula la firma del usuario `42` (en tu servidor real, con su id):
   ```bash
   node -e "console.log(require('crypto').createHmac('sha256', process.argv[1]).update('42').digest('hex'))" '<secreto>'
   ```
3. En `index.html`, después del código del widget:
   ```html
   <script>
     Omni.setUser({ identifier: '42', identifierHash: '<firma>', name: 'Ana Gómez', email: 'ana@example.com' });
   </script>
   ```
4. Recarga: la conversación queda a nombre de Ana. Abre el mismo `index.html` en otro navegador: ve la misma conversación.
5. Con **Seguridad → «Exigir visitantes identificados»**, una firma mala o ausente muestra «No pudimos verificar tu sesión».
6. **Rotar el secreto**: el anterior sigue valiendo 24 horas, para que cambies tu servidor sin cortar a nadie.
7. **Email y teléfono probados** (spec 0065): si tu sitio ya verificó el email o el teléfono del usuario, firma también esos datos y pásalos como `claimsHash`. Con eso cuentan como probados y omni puede unir el contacto con el de WhatsApp (ver `docs/guides/contacts/UNIFICATION.md`):
   ```bash
   node -e "console.log(require('crypto').createHmac('sha256', process.argv[1]).update('42\nana@example.com\n+5491122334455').digest('hex'))" '<secreto>'
   ```
   ```js
   Omni.setUser({ identifier: '42', identifierHash: '<firma>', email: 'ana@example.com', phone: '+5491122334455', claimsHash: '<firma de los datos>' });
   ```

## Paso 7 · Como en producción (opcional)

`make prod-local-up` construye las imágenes y sirve el chat web desde su propio host, https://widget.localhost:8443 (acepta el certificado local de Caddy). El código de la pestaña **Instalación** ya usa esa dirección. `bash scripts/prod-local.sh smoke` comprueba que `sdk.js` responde ahí y que ese host no sirve el dashboard.

## Paso 8 · Encuesta de satisfacción dentro del chat (spec 0079)

1. En la bandeja del chat web, **Satisfacción**: enciéndela (la [guía de satisfacción](../csat/README.md), Paso 1).
2. Escribe desde el sitio de prueba, responde como agente y **Resolver**.
3. En el widget aparece el texto de la encuesta y debajo cinco caras, sin enlace. **Enviar calificación** está apagado hasta elegir una cara.
4. Elige 🙂, escribe «Bien» y **Enviar calificación**: «¡Gracias! Puedes cambiarla mientras la encuesta siga abierta.». En el panel, el hilo dice «El cliente calificó 4 de 5».
5. Elige 😄 y **Cambiar calificación**: el hilo suma «El cliente calificó 5 de 5» y el panel de la conversación muestra 5.
6. Para ver una cerrada sin esperar la ventana: `psql "$DATABASE_URL" -c "UPDATE csat_surveys SET expires_at = now() - interval '1 minute'"` y recarga el widget: «Gracias por tu calificación. La encuesta ya cerró.» con las caras apagadas.

## Lo que todavía no hace

- **Adjuntos**: el widget solo envía texto. Van en una spec propia para todos los canales.
- **Transcripción por email**, campañas, artículos de ayuda y videollamada: fuera de esta spec.
