# Chatwoot: firma del agente (referencia para la spec 0080)

Fuentes @v4.21.0 (solo comportamiento, nada de `enterprise/`): `app/models/user.rb`, `app/controllers/api/v1/profiles_controller.rb`,
`app/javascript/dashboard/routes/dashboard/settings/profile/Index.vue`,
`app/javascript/dashboard/helper/editorHelper.js`, `app/javascript/dashboard/components/widgets/conversation/ReplyBox.vue`.

## Qué hace

- **Dónde se guarda**: `users.message_signature`, un texto en Markdown en el perfil. Es uno solo por persona, aunque trabaje en varias cuentas.
- **Cuándo se agrega**: un interruptor por tipo de canal en el editor, guardado en la configuración de la interfaz de la persona. Las notas internas nunca la llevan.
- **Cómo**: el editor mete la firma **dentro del texto**, después de un separador `--`, y la saca y la vuelve a meter cada vez que cambia el interruptor, el canal o el borrador. Para eso tiene varias funciones que buscan la firma al final del texto, limpian separadores y líneas vacías, y adaptan el Markdown por canal.
- **Lo que no firma**: macros, automatizaciones, la API y los mensajes de campañas.

## Problemas que vemos

1. Poner la firma dentro del texto editable obliga a buscarla y sacarla una y otra vez. El propio código tiene muchos casos especiales (separadores escapados, líneas vacías sueltas, borradores viejos), y los tickets de Chatwoot muestran firmas duplicadas, firmas que quedan en el borrador y texto del agente que se borra al quitarla.
2. La persona puede editar la firma dentro del mensaje sin querer, y entonces el editor ya no la reconoce.
3. Una sola firma por persona: quien atiende a dos empresas firma igual en las dos.
4. El interruptor vive en la configuración de la interfaz y depende del tipo de canal; no hay una elección simple de «dónde empieza encendida».

## Qué tomamos

Firma en el perfil, agregada debajo de las respuestas y nunca en notas, con un interruptor en el editor.

## Qué hacemos distinto

- La firma **no entra en el texto editable**: el editor la muestra aparte, debajo, y se agrega recién al enviar. No hay que buscarla ni sacarla.
- Una firma por persona **y por empresa**.
- Una sola elección de dónde empieza encendida: bandejas de email (por defecto), todos los canales o ninguno; el interruptor cambia solo ese mensaje.
- El límite de caracteres del canal cuenta la firma.
