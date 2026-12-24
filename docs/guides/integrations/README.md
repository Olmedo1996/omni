# Claves de API: cómo probarlas en local

> Estado en omni: spec 0043, parte 1 (claves de API). Sin flag. **Ajustes → Integraciones** la ven y la cambian solo los administradores. Los webhooks salientes llegan en la parte 2.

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
- Las pruebas automáticas: `go test -tags integration -run TestAPIKeys ./internal/bootstrap/` (con PostgreSQL de prueba) y `npx vitest run src/modules/apikeys` en `web/apps/dashboard`.
