# Chatwoot v4.21.0: atributos obligatorios para resolver

Fuente: el código del panel de `chatwoot/chatwoot` v4.21.0 fuera de `enterprise/` (componentes Vue, composables, ajustes de cuenta) y su documentación pública. La validación del servidor vive en `enterprise/` y no se leyó; lo que dice este documento sobre el servidor sale de los comentarios del panel. Solo comportamiento; no se copia código.

## Qué hace
- **Dónde se configura**: Ajustes → «Conversation Workflow» → «Required attributes». El administrador elige atributos de conversación (los de la 0038 en omni) de una lista y los quita uno a uno. Se guarda en los ajustes de la cuenta como una lista de claves (`conversation_required_attributes`). Es una función de pago (marca de la cuenta y aviso de plan en la nube).
- **Al resolver una conversación**: el botón Resolver revisa los atributos obligatorios vacíos. Si falta alguno, abre un modal con esos campos; al guardarlo, actualiza los atributos y resuelve.
- **Qué cuenta como vacío**: nulo, ausente o texto en blanco. En una casilla, `false` cuenta como respondido; solo nulo es vacío. `0` es un número válido.
- **Atributo borrado**: deja de pedirse (se filtra al leer la lista).
- **Acciones masivas**: al resolver varias, salta las que tienen vacíos y avisa «resolvimos algunas»; si todas tienen vacíos no hace nada y lo dice.
- **Macros**: una macro que resuelve abre el mismo modal. Si la persona lo cierra sin completar, la macro corre igual y el servidor deja la conversación sin resolver.
- **Reglas de automatización**: no hay rastro en el panel; el servidor es empresa y no se leyó.

## Problemas que vemos
1. El panel decide con lo que tiene en memoria: si el atributo cambió en otra pestaña, puede pedir de más o de menos; la regla real está solo en la edición de pago.
2. La lista es de toda la cuenta: no se puede pedir «motivo de baja» solo en la bandeja de ventas.
3. Una macro cerrada sin completar «corre igual» y la persona no ve claro que no se resolvió.
4. No hay forma de saber desde la API qué faltó.

## Qué hacemos en omni
- La regla vive en el servidor (siempre, sin edición de pago): `resolve` responde `422 required_attributes_missing` con las claves que faltan, para personas, la API pública, las acciones masivas, las macros y las reglas.
- Se marca en el propio atributo («Obligatorio para resolver»), con alcance opcional por bandejas.
- Resolver acepta los valores que faltan en la misma llamada y los guarda en la misma transacción.
- Masivo, macros y reglas no resuelven la conversación que tiene vacíos y lo dicen con el motivo, sin frenar el resto de pasos.
