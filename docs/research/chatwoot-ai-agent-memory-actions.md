# Chatwoot: memorias y acciones del asistente de IA (Captain)

Fuente: la guía pública de Chatwoot (categoría Captain del centro de ayuda), leída el 2026-12-28: «How to use Captain Memories?», «How to Set Up Custom Tools for Captain?» y «Lesson 5: AI actions». La lógica de Captain está en `enterprise/` y no se leyó: aquí solo hay comportamiento visible para el usuario. Sigue a la [investigación del asistente](chatwoot-ai-assistant.md) (spec 0048).

## Memorias
- Son **notas del contacto**, no preguntas frecuentes. El admin las activa por asistente («Capture key details as memories from customer interactions»).
- Se crean al **resolver** una conversación de una inbox conectada al asistente, la haya atendido la IA o una persona, si quedan créditos.
- Guardan preferencias, productos o planes que usa, preguntas o problemas que repite, necesidades especiales (una integración) y contexto (tamaño del equipo).
- Aparecen en las notas del contacto con autor «Bot» y en la barra lateral de la conversación. Un agente puede **borrarlas pero no editarlas**.
- **El asistente no las usa al contestar al cliente**: solo sirven al equipo y al Copilot.
- La guía no dice cuánto se guardan ni quién más las ve; solo aconseja avisar al cliente en la política de privacidad.
- Aparte hay dos opciones del asistente: leer los mensajes anteriores de la misma conversación y leer los atributos del contacto (plan, fecha de alta).

## Acciones incluidas
- Disponibles: buscar en la base, pasar a una persona y resolver la conversación cuando la pregunta quedó respondida.
- «Próximamente» en la guía: nota del contacto, nota privada, prioridad y etiqueta. Un ejemplo de la misma guía las usa igual, sin explicar la diferencia.
- El asistente elige qué acción hacer según la conversación; no hay paso de revisión.

## Herramientas propias (llamadas HTTP)
- Plan Business o Enterprise; en instalación propia las enciende el superadmin. Solo los admins las crean y ven las credenciales. Hasta 50 por asistente (otra página dice 15 por cuenta).
- Campos: nombre (55 caracteres), **descripción** (de ella depende que el modelo la use: una vaga no se usa nunca, dos parecidas se confunden), método (GET, POST, PUT, PATCH, DELETE), URL HTTPS con `{{ variables }}`, autenticación (ninguna, Bearer, Basic, API key), hasta 16 encabezados fijos, parámetros (nombre, tipo, descripción, obligatorio), plantilla del cuerpo (Liquid) y **plantilla de la respuesta** para pasar al modelo solo los campos útiles (sin ella va el JSON entero).
- **Correo verificado**: un parámetro especial recibe el correo del cliente solo después de un código de 6 dígitos; el modelo no lo ve ni lo cambia. El encabezado del correo sin verificar lo puede escribir cualquiera, así que la guía pide no usarlo para datos privados.
- Límites: conectar en 2 s, responder en 20 s, hasta 1 MB. Bloquea HTTP sin TLS, direcciones IP, localhost, redes privadas y `.local`.
- Prueba: «Test connection» solo sirve sin variables ni cuerpo; lo demás se prueba en el playground.
- Advertencias de la propia guía: el modelo puede llamar cualquier herramienta definida, así que las de escritura deben ser acotadas y, si no se pueden deshacer, ir detrás de un paso de confirmación en un escenario. El texto que devuelve una API puede traer instrucciones que el modelo siga: devolver solo campos estructurados.
- Fallos frecuentes según la guía: endpoint lento o respuesta grande, que terminan en traspaso; herramienta en otro asistente; correo verificado vencido.

## Qué tomamos y qué cambiamos en omni
- Tomamos: memorias del contacto al terminar una conversación, visibles para el equipo y borrables; acciones incluidas (etiqueta, prioridad, nota, equipo, resolver); herramientas HTTP con descripción, parámetros tipados, autenticación guardada cifrada, plantilla de respuesta y bloqueo de redes privadas.
- Cambiamos: **el asistente sí usa las memorias** al contestar (para eso se piden), y el equipo las puede editar, agregar a mano y borrar.
- Cambiamos: nada sensible en las memorias: el modelo recibe la regla y omni descarta las que parecen tarjetas, documentos, contraseñas o códigos.
- Cambiamos: la **confirmación de una acción que cambia algo no la decide el modelo**: omni pregunta al cliente con botones Sí/No (spec 0062) y la llamada sale solo si el cliente toca Sí.
- Cambiamos: la identidad del cliente que reciben las herramientas la pone omni desde el canal (el teléfono de WhatsApp, el correo del canal de correo, el visitante identificado del widget), nunca el modelo. Una herramienta que necesita identidad no se ofrece si el canal no la da.
- Cambiamos: cada llamada sale firmada (`X-Omni-Signature`, como los webhooks de la spec 0043) para que el sistema que la recibe sepa que viene de omni.
- Cambiamos: en el chat de prueba las herramientas de lectura corren de verdad y las de escritura se muestran sin enviarse.
- Cambiamos: cada acción queda en la línea de tiempo de la conversación con su resultado, y una herramienta que falla dos veces pasa la conversación a una persona con el motivo, nunca en silencio.
- Dejamos fuera: escenarios con pasos (los cubre el constructor de flujos de la spec 0063), métodos PUT, PATCH y DELETE (GET para leer y POST para cambiar alcanzan y son más fáciles de acotar).
