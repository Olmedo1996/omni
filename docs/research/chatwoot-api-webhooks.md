# Chatwoot: claves de API y webhooks salientes

Referencia: Chatwoot v4.21.0 (solo comportamiento; sin copiar código ni leer `enterprise/`).

## Claves de API
- Cada persona tiene **un** token de acceso (`access_tokens`, `app/models/access_token.rb @v4.21.0`, polimórfico: usuario o bot). Se ve en el perfil y se puede regenerar.
- Se manda en la cabecera `api_access_token` o como `Authorization: Bearer` (`app/controllers/concerns/access_token_auth_helper.rb @v4.21.0`).
- El token actúa como la persona, en **todas** sus cuentas y con **todos** sus permisos: no tiene alcance, ni caducidad, ni registro de último uso. Se guarda tal cual en la base.
- Los bots de agente tienen su propio token, limitado a unas pocas acciones (mostrar y cambiar conversaciones, crear mensajes, asignar, etiquetas).
- Hay un guardia que bloquea los pedidos con token de quien debe activar la verificación en dos pasos y no lo hizo (`mfa_enforcement_guard.rb`).
- Límite general por IP (`config/initializers/rack_attack.rb`, 3000 por minuto); no hay límite por token.

## Webhooks salientes
- Tabla `webhooks` (`app/models/webhook.rb @v4.21.0`): nombre, URL (única por cuenta), lista de eventos, tipo cuenta o bandeja, y un secreto.
- Eventos: conversación creada, actualizada y cambio de estado, mensaje creado y actualizado, widget abierto, contacto creado y actualizado, bandeja creada y actualizada, escribiendo, artículos.
- Envío (`lib/webhooks/trigger.rb @v4.21.0`): POST JSON con `SafeFetch` (protección de red interna), 5 s de espera, cabeceras `X-Chatwoot-Delivery`, `X-Chatwoot-Timestamp` y `X-Chatwoot-Signature: sha256=HMAC(secreto, "ts.cuerpo")`.
- **Sin reintentos** para los webhooks de cuenta: un fallo queda en el log del servidor y se pierde. Solo los bots reintentan con 429 o 500.
- No hay historial de entregas en la interfaz, ni botón de reenvío, ni aviso cuando un destino deja de responder.
- El cuerpo es el `webhook_data` de cada modelo: incluye la cuenta, la bandeja, la conversación y el remitente; cambia con el modelo, sin versión.

## Problemas a evitar en omni
1. Un token que lo puede todo, para siempre y guardado en claro.
2. Entregas perdidas en silencio y sin forma de saber qué pasó.
3. Cuerpos sin versión que cambian con el modelo interno.
4. Un destino caído que sigue recibiendo intentos para siempre sin que nadie se entere.
