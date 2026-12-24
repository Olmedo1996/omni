# Claves de API y webhooks: cómo probarlos en local

> Estado en omni: spec 0043, partes 1 (claves de API) y 2 (webhooks salientes). Sin flag. **Ajustes → Integraciones** la ven y la cambian solo los administradores.

Qué trae:

- **Claves de API de la empresa**: un administrador crea hasta 20 activas, cada una con nombre, permiso (**Lectura y escritura** o **Solo lectura**) y caducidad (30 días, 90 días, 1 año o sin caducidad).
- La clave se muestra **una sola vez**, al crearla. Omni guarda solo su huella; la lista muestra sus últimos cuatro caracteres para reconocerla.
- Otro sistema la manda en la cabecera `Authorization: Bearer omni_…`, sin cookie ni sesión. Ve la empresa como un agente que ve todas las bandejas: contactos, conversaciones, mensajes, adjuntos, bandejas, equipos, respuestas guardadas, atributos y búsqueda. Nunca cambia ajustes, miembros ni claves, ni usa la IA.
- **Solo lectura**: cualquier escritura responde `403 read_only_key`.
- Hasta 600 llamadas por minuto por clave; luego `429` con `Retry-After`.
- **Revocar** la deja sin efecto al instante (`401 invalid_api_key`). Las revocadas se ven 30 días en la lista.
- Lo que hace una clave queda a nombre de la clave: una nota o un mensaje enviado por la API muestra el nombre de la clave como autor.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva).
2. Entra como administrador de una empresa (la de demo sirve).

## Paso 1 · Crear una clave

1. **Ajustes → Integraciones** → **Nueva clave**.
2. Nombre «CRM», sin marcar **Solo lectura**, caducidad **90 días**. **Crear clave**.
3. Aparece «Copia la clave ahora» con la clave completa. **Copiar** y guárdala en la terminal:
   ```bash
   export OMNI_KEY='omni_...'
   ```
4. **Listo, la guardé**. La fila dice «CRM», `omni_…` con sus cuatro últimos caracteres, «Lectura y escritura», la fecha de caducidad, «Sin usar» y **Activa**.
5. Otra clave con el nombre «CRM» responde «Ya hay una clave activa con ese nombre.».

## Paso 2 · Usarla desde otro sistema

```bash
curl -s -H "Authorization: Bearer $OMNI_KEY" http://localhost:8080/api/v1/inboxes | jq '.items[].name'
curl -s -H "Authorization: Bearer $OMNI_KEY" 'http://localhost:8080/api/v1/conversations?status=open' | jq '.items | length'
curl -s -X POST -H "Authorization: Bearer $OMNI_KEY" -H 'Content-Type: application/json' \
  -d '{"name":"Cliente desde la API","email":"api@example.com"}' http://localhost:8080/api/v1/contacts | jq '.id'
```

- La primera muestra las bandejas, la segunda cuenta las conversaciones abiertas y la tercera crea un contacto, que aparece en **Contactos**.
- Recarga **Ajustes → Integraciones**: «Último uso» ya tiene fecha.
- Lo que la clave no puede: `curl -s -H "Authorization: Bearer $OMNI_KEY" http://localhost:8080/api/v1/api-keys` responde `403`. Una clave inventada (`omni_xxx`) responde `401 invalid_api_key`.

## Paso 3 · Solo lectura y revocar

1. Crea otra clave «Reportes» con **Solo lectura**. Con ella el `GET /api/v1/inboxes` funciona y el `POST /api/v1/contacts` responde `403 read_only_key`.
2. En la fila de «CRM», **Revocar** y confirma. Aparece «Clave revocada.» y la fila pasa a **Revocada**.
3. El mismo `curl` de bandejas con la clave de «CRM» responde `401 invalid_api_key`.

## Qué mirar si algo falla

- `401` con una clave recién creada: revisa que copiaste la clave completa (69 caracteres, empieza con `omni_`).
- `403` en una ruta de lectura: la API pública solo abre las rutas listadas arriba; la configuración de la empresa queda para el panel.
- Las pruebas automáticas: `go test -tags integration -run 'TestAPIKeys|TestWebhooks' ./internal/bootstrap/` (con PostgreSQL de prueba) y `npx vitest run src/modules/apikeys` en `web/apps/dashboard`.

# Webhooks salientes

Qué trae:

- Un **webhook** manda un POST a otra dirección cada vez que pasa un evento elegido: conversación nueva, resuelta, reabierta o pospuesta, asignada, mensaje nuevo (sin notas privadas), contacto nuevo o cambiado, y calificación de una encuesta. Puede limitarse a algunas bandejas; los eventos de contactos no tienen bandeja y siempre van.
- Cada entrega lleva `X-Omni-Event`, `X-Omni-Delivery` (el mismo en cada reintento) y `X-Omni-Signature: t=<hora unix>,v1=<HMAC-SHA256 de "t.cuerpo" con el secreto>`. El secreto (`whsec_…`) se ve una sola vez.
- El destino tiene 10 segundos para responder 2xx. Si no, omni reintenta a 1 min, 5 min, 30 min, 2 h, 6 h y 12 h. Si las entregas fallan tres días seguidos, el webhook se **pausa** y los administradores reciben un correo.
- **Probar** manda un `webhook.test` y muestra la respuesta al instante. **Rotar secreto** da uno nuevo; el anterior sigue firmando 24 horas. **Reenviar** manda otra vez una entrega terminada, con el mismo id. El historial guarda 7 días.

## Paso 0 · Preparar

1. `WEBHOOK_ALLOW_PRIVATE_NETWORK=true` en `.env` (solo en desarrollo: deja mandar a direcciones locales) y `make dev`.
2. Un receptor en otra terminal que muestre lo que llega:
   ```bash
   python3 - <<'PY'
   from http.server import BaseHTTPRequestHandler, HTTPServer
   class H(BaseHTTPRequestHandler):
       def do_POST(self):
           body = self.rfile.read(int(self.headers['Content-Length']))
           print(self.headers['X-Omni-Event'], self.headers['X-Omni-Signature'])
           print(body.decode())
           self.send_response(200); self.end_headers()
   HTTPServer(('127.0.0.1', 8770), H).serve_forever()
   PY
   ```

## Paso 1 · Crear y probar

1. **Ajustes → Integraciones → Webhooks → Nuevo webhook**: nombre «Local», dirección `http://127.0.0.1:8770/omni`, eventos **Mensaje nuevo** y **Contacto nuevo**. **Crear webhook**.
2. Copia el secreto de firma y **Listo, lo guardé**. La fila dice **Activo**.
3. **Abrir** → **Probar**: aparece «Prueba enviada: Entregada, Código 200.» y el receptor imprime `webhook.test` con su firma.
4. Escribe un mensaje desde un contacto nuevo (por ejemplo con `make whatsapp-fake` o el chat web): el receptor imprime `contact.created` y `message.created` con el texto. El historial del webhook muestra las entregas, con **Ver cuerpo**.

## Paso 2 · Comprobar la firma

Con el secreto y lo que imprimió el receptor:

```bash
python3 -c "import hmac,hashlib,sys; t,body,secret=sys.argv[1:]; print('v1='+hmac.new(secret.encode(), (t+'.'+body).encode(), hashlib.sha256).hexdigest())" '<t>' '<cuerpo>' 'whsec_...'
```

Debe coincidir con el `v1=` de la cabecera.

## Paso 3 · Fallos, pausa y reenvío

1. Detén el receptor y manda otro mensaje: la entrega queda **Pendiente**, «el destino no respondió» o «no se pudo conectar», con el próximo intento a 1 minuto.
2. Vuelve a levantar el receptor: al minuto la entrega pasa a **Entregada**.
3. **Reenviar** en esa entrega: el receptor la recibe otra vez con el mismo `X-Omni-Delivery`.
4. **Rotar secreto**: el detalle dice hasta cuándo firma también el anterior, y **Probar** trae dos `v1=` en la firma.
5. La pausa tarda tres días de fallos: en local se ve en el test `go test -tags integration -run TestWebhooks ./internal/bootstrap/`, que también comprueba el correo a los administradores.
