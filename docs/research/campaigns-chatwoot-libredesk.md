# Campañas: cómo las hacen Chatwoot y libredesk

> Fuentes: Chatwoot v4.21.0 comunitario (`app/models/campaign.rb`, `app/services/whatsapp/oneoff_campaign_service.rb`, `app/jobs/campaigns/*`, issue #12821). libredesk, fork de pdf3rn (esquema y comportamiento del paquete de campañas; AGPL: solo comportamiento y diseño, sin código). No se leyó `enterprise/`.

## Chatwoot

- Dos tipos: **continua** (mensaje proactivo del widget según URL y tiempo en la página) y **puntual** (SMS o WhatsApp a una audiencia, con fecha).
- La audiencia son **etiquetas** de contactos; nada más.
- WhatsApp manda una plantilla con variables Liquid, en lotes de 100 contactos por job, con un candado de Redis por campaña.
- **No guarda a quién se envió**: no hay fila por destinatario. Los errores van solo al log, una campaña no muestra cuántos fallaron, se entregaron, se leyeron o respondieron (esa analítica es enterprise).
- **No hay consentimiento ni baja**: se envía a todo contacto con la etiqueta, aunque haya pedido no recibir más.
- Estados: activa, en proceso, terminada. No se puede pausar ni cancelar una en curso.
- Issue #12821: una campaña de 3.000 contactos envió el mismo mensaje 2 o 3 veces porque el cron volvía a tomar una campaña en curso. Lo corrigieron con un candado; el envío por contacto sigue sin ser idempotente.
- El correo no tiene campañas.

## libredesk (fork)

- Solo WhatsApp: una plantilla aprobada a los contactos de un **segmento** guardado (reglas por etiquetas, canal, consentimiento y atributos).
- **Consentimiento de marketing** en el contacto: desconocido, aceptado o revocado, con su historial (quién, cuándo y por dónde).
- La campaña elige si envía solo a quienes aceptaron o a todos los que no revocaron.
- **Palabras de baja** configurables (STOP, BAJA, UNSUBSCRIBE, CANCELAR) con una respuesta: el contacto que las escribe queda revocado.
- Una **fila por destinatario** con estado (pendiente, enviando, en cola, omitido, fallido), motivo, conversación y mensaje. La entrega y la lectura salen del mensaje; «respondió» es cualquier mensaje del cliente después del envío.
- **Ritmo** en mensajes por minuto (1 a 600), estados borrador, programada, en curso, pausada, terminada y cancelada.
- Informe por estado y exportación de destinatarios.

## Qué toma omni

- De libredesk: consentimiento con historial, palabras de baja, fila por destinatario única por (campaña, contacto), ritmo, pausa y cancelación, informe con entregados, leídos y respondidos.
- De Chatwoot: la plantilla con variables del contacto y la idea de lotes.
- Propio: la audiencia es el filtro de contactos de la spec 0038 (o una vista guardada), así no hace falta un segundo constructor de reglas. Envío idempotente por (campaña, contacto) en PostgreSQL, sin candados de Redis. También correo, con enlace de baja y la cabecera `List-Unsubscribe`.
