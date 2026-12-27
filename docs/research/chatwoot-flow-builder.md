# Constructor de flujos: cómo lo resuelve Chatwoot y qué toma omni

> Referencia: Chatwoot v4.21.0 (solo el código abierto, sin `enterprise/`). Solo comportamiento y diseño; nada de código.

## Qué hay en Chatwoot

- **No trae un constructor visual de flujos.** No hay pantalla de lienzo ni modelo de flujo en `app/models` ni en las rutas del panel.
- **Agent bots** (`AgentBot`, `bot_type: webhook`): Chatwoot manda cada evento de la conversación a una URL externa (`outgoing_url`) y el bot responde por la API. La lógica del bot vive fuera, en otro servicio que la empresa programa.
- **Dialogflow** como integración (`hooks` con `app_id: dialogflow`): Google lleva la conversación; Chatwoot solo la pasa.
- **Estado pendiente**: cuando la bandeja tiene un bot activo, la conversación nueva nace `pending` y queda fuera de la cola hasta el traspaso (`bot_handoff!`, que la pasa a `open` y avisa con un evento). Una sola integración de bot por bandeja (`conflicting_bot_provider`).
- **Mensajes de bot**: `input_select` (opciones), `cards`, `form`, `input_email`, `input_csat`. Las personas no pueden mandarlos desde el panel (omni sí, spec 0062).
- **Captain** (IA) vive en `enterprise/` y no se leyó.

## Problemas que vemos

- Armar un menú simple («Ventas / Soporte / horario») exige programar y alojar un servicio aparte.
- El traspaso depende de que el bot externo llame a la API; si el servicio cae, la conversación queda pendiente sin que nadie la vea.
- No hay versión: un cambio en el bot externo afecta a las conversaciones que ya estaban a mitad de camino.

## Qué toma omni

- El estado pendiente mientras atiende algo que no es una persona y el traspaso a la cola, igual que el asistente de IA (spec 0048).
- Una sola atención automática por conversación: flujo o asistente, nunca los dos.
- Las opciones de la spec 0062 como el bloque central del flujo.

## Qué mejora omni

| Tema | Chatwoot v4.21.0 | omni |
|---|---|---|
| Armar un flujo | programar un bot externo | lienzo con bloques que se arrastran y conectan |
| Cuándo empieza | toda conversación de la bandeja | una regla de automatización (condiciones ya conocidas) |
| Traspaso | lo pide el bot externo | bloque «Pasar a una persona», más traspaso automático si algo falla |
| Cambios | afectan a todas | versión publicada; las conversaciones en curso siguen con la suya |
| Probar | en producción | **Probar** en el mismo constructor, sin canal |
| Si una persona contesta | el bot sigue | el flujo se detiene |
