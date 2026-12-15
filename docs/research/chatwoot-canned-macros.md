# Chatwoot: respuestas predefinidas y macros (comportamiento)

> Leído en Chatwoot v4.20.3 (solo comportamiento, nada de `enterprise/`, nada de código copiado). Fecha: 2026-12-15. Para la spec [0024](../../specs/0024-canned-responses-and-macros/spec.md).

## 1. Respuestas predefinidas (canned responses)

**Qué hace**
- Un texto con un atajo (`short_code`) por cuenta. Sin dueño, sin carpetas, sin adjuntos (`app/models/canned_response.rb:1-21 @v4.20.3`).
- El atajo es único por cuenta; atajo y contenido son obligatorios (`app/models/canned_response.rb:16-19 @v4.20.3`).
- Búsqueda por `ILIKE` en atajo y contenido, ordenada: atajo que empieza por el texto, luego atajo que lo contiene, luego contenido (`app/models/canned_response.rb:23-31 @v4.20.3`, `app/controllers/api/v1/accounts/canned_responses_controller.rb:34-44 @v4.20.3`).
- En el composer se insertan escribiendo `/` y eligiendo de un menú (`app/javascript/dashboard/components/widgets/conversation/ReplyBox.vue:852 @v4.20.3`).
- Variables `{{contact.name}}`, `{{agent.name}}`, `{{inbox.name}}`… de una lista fija (`app/javascript/shared/constants/messages.js:101-155 @v4.20.3`). Si al enviar queda una variable sin valor, pide confirmación (`ReplyBox.vue:980-998 @v4.20.3`).

**Puntos débiles**
- **Cualquier agente crea, cambia y borra las respuestas de toda la cuenta**: el controlador no autoriza (`canned_responses_controller.rb:8-22 @v4.20.3`) y la ruta de ajustes se abre a todos los roles (`app/javascript/dashboard/routes/dashboard/settings/canned/canned.routes.js:27 @v4.20.3`). Un agente puede reescribir lo que envía todo el equipo.
- No hay respuestas personales: lo que uno guarda para sí lo ve toda la cuenta.
- Sin límites de cantidad ni de tamaño en el modelo.
- Issue #15250: un mensaje enviado con respuesta predefinida no dispara la automatización de «mensaje creado» ([chatwoot-issues](chatwoot-issues.md) §3).

## 2. Macros

**Qué hace**
- Una macro es un nombre y una lista de acciones en JSON, `personal` o `global` (`app/models/macro.rb:1-29 @v4.20.3`).
- Acciones permitidas: enviar mensaje, nota privada, adjunto, añadir y quitar etiqueta, asignar y quitar agente o equipo, silenciar, cambiar estado, resolver, posponer, prioridad, enviar transcripción por email y webhook (`app/models/macro.rb:33-35 @v4.20.3`). La validación solo mira el nombre de la acción, no sus parámetros (`app/models/macro.rb:68-75 @v4.20.3`).
- Visibilidad: un agente solo crea personales; las globales las cambia o borra un administrador; cada uno ve las globales y las suyas (`app/models/macro.rb:37-46 @v4.20.3`, `app/policies/macro_policy.rb:1-35 @v4.20.3`).
- Ejecutar: `POST …/macros/:id/execute` con ids de conversaciones; responde 200 al instante y un job hace el trabajo (`app/controllers/api/v1/accounts/macros_controller.rb:50-54 @v4.20.3`, `app/jobs/macros_execution_job.rb:1-27 @v4.20.3`).
- El job salta las conversaciones que la persona no puede ver y solo lo deja en el log del servidor (`app/jobs/macros_execution_job.rb:19-22 @v4.20.3`).
- Cada acción corre por separado; si una falla, se registra la excepción y sigue con la siguiente (`app/services/macros/execution_service.rb:10-21 @v4.20.3`). Sin transacción común.
- «Asignar agente» con `self` asigna a quien ejecuta (`app/services/macros/execution_service.rb:25-28 @v4.20.3`).

**Puntos débiles**
- **Sin resultado visible**: el agente recibe 200 aunque la macro no haga nada. Issue #15919: «asignar agente» no hace nada si el agente no es miembro del inbox, sin error (`app/services/action_service.rb:47-50 @v4.20.3`).
- **Sin atomicidad**: la mitad de las acciones puede aplicarse y la otra mitad no.
- **Sin idempotencia**: un doble clic ejecuta la macro dos veces (dos mensajes enviados).
- Issue #13144: una macro con varios mensajes genera webhooks con contenido equivocado.
- Los parámetros no se validan al guardar: una macro puede apuntar a una etiqueta, un equipo o un agente que ya no existe y fallar en silencio al ejecutarla.

## 3. Acciones masivas (relacionado)
- `POST …/bulk_actions` encola un job para varias conversaciones: estado, asignado, equipo, etiquetas (`app/controllers/api/v1/accounts/bulk_actions_controller.rb:1-43 @v4.20.3`). Mismo patrón: 200 inmediato y sin resultado por conversación.

## 4. Qué tomamos y qué mejoramos en omni
| Chatwoot | omni |
|---|---|
| Respuestas solo de cuenta, editables por cualquier agente | Personales (de cada uno) y compartidas (las gestionan administración y supervisión) |
| Variables resueltas en el navegador, aviso si falta una | Igual en el composer (el agente ve el texto final antes de enviar); en macros, el servidor las resuelve y una variable sin valor detiene esa conversación con motivo |
| Macro asíncrona, 200 sin resultado | Ejecución en la petición, todas las acciones de una conversación en una transacción, resultado por acción visible |
| Doble clic = doble ejecución | Clave de idempotencia por ejecución |
| Parámetros sin validar al guardar | Referencias (equipo, agente, etiqueta) validadas al guardar y otra vez al ejecutar |
| Sin rastro en la conversación | Evento en la línea de tiempo: «Macro X aplicada por Y» |
| Mismo evento de mensaje según la vía (#15250) | Un mensaje de respuesta predefinida o de macro es un mensaje normal con `origin` en el evento |
