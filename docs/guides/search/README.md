# Búsqueda: cómo probarla en local

> Estado en omni: spec 0032. Sin flag. Todos la ven; cada uno encuentra solo lo de sus bandejas.

Qué trae:

- **Pantalla de búsqueda** (menú **Buscar**, o la tecla `/` desde cualquier pantalla) con pestañas **Todo**, **Conversaciones**, **Mensajes** y **Contactos**. La paleta de comandos de la bandeja (Ctrl/Cmd+K) también tiene «Buscar…».
- **Mensajes y notas internas**: todas las palabras, en cualquier orden, sin importar mayúsculas ni tildes; la última palabra como prefijo («factu» encuentra «facturas»); entre comillas, las palabras seguidas. También encuentra por el **nombre de un archivo** adjunto. Más recientes primero.
- **Conversaciones**: por número (`1532` o `#1532`, primero en la lista) y por los datos de su contacto.
- **Contactos**: por nombre (sin tildes), email, teléfono (con o sin `+`, espacios, guiones o el 0 de adelante) e identificador del canal.
- **Filtros** en Mensajes y Conversaciones: fechas, bandeja, remitente (cliente, agente, regla o nota interna) y estado. Viven en la dirección: se puede compartir una búsqueda.
- **Resaltado** de las palabras encontradas, **búsquedas recientes** (las últimas 5 de esa empresa, solo en ese navegador) y teclado: flechas para moverse, Enter para abrir.
- **Abrir un mensaje** lleva a su conversación con el mensaje marcado.
- **Tiempo máximo** de 3 s por búsqueda (`SEARCH_TIMEOUT`): si se pasa, se ve un error con **Reintentar**, nunca «sin resultados».

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
2. Necesitas una bandeja con mensajes. Lo más rápido es WhatsApp con el Meta falso: sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y crea la bandeja.
3. Manda unos mensajes:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"José Pérez","text":"Hola, mi pedido es el 4412 y la Facturación no llegó"}'
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550002","name":"Ana","text":"Quiero cambiar la dirección de entrega"}'
   ```

## Paso 1 · Buscar mensajes

1. En la bandeja pulsa `/`: se abre **Buscar** con el cursor en la caja.
2. Escribe `4412 pedido`: en **Todo → Mensajes** aparece el mensaje de José con las dos palabras marcadas.
3. Prueba `facturacion`, `FACTU` y `"es el 4412"`: lo encuentra. `"el es 4412"` (otro orden entre comillas) no.
4. Abre el resultado: la conversación se abre con el mensaje marcado.
5. En la conversación escribe una **nota interna** «revisar el reembolso». Busca `reembolso`: sale marcada como «Nota interna».

## Paso 2 · Conversaciones, contactos y filtros

1. Pestaña **Conversaciones**: busca el número de la conversación de José (`#N`): sale primera. Busca `jose` o `perez`: también.
2. Pestaña **Contactos**: busca `5491155550001` o `jose`. Sale con la cantidad de conversaciones.
3. Pestaña **Mensajes** con `pedido`: cambia **Remitente** a «Nota interna» (sin resultados, con **Quitar filtros**) y después a «Cliente». Copia la dirección de la página y ábrela en otra pestaña: la búsqueda y los filtros siguen.
4. Con la caja vacía y enfocada, aparecen las **búsquedas recientes**.

## Paso 3 · Permisos

1. Invita a un agente (o usa uno que tengas) que **no** sea miembro de la bandeja de WhatsApp.
2. Con ese agente busca `pedido`: no encuentra nada. Busca `jose` en Contactos: lo ve (los contactos no son por bandeja, como su lista), con 0 conversaciones.
3. Agrégalo a la bandeja (**Ajustes → Bandejas → Miembros**) y busca otra vez: ahora sí.

## Paso 4 · Tiempo máximo (opcional)

1. Arranca el backend con `SEARCH_TIMEOUT=500ms`.
2. En otra terminal bloquea la tabla de mensajes un momento:
   ```bash
   make db-shell   # luego: BEGIN; LOCK TABLE messages IN ACCESS EXCLUSIVE MODE;
   ```
3. Busca algo: la sección Mensajes dice «La búsqueda tardó demasiado…» con **Reintentar**; Conversaciones y Contactos se muestran igual. Termina con `ROLLBACK;`.

## Qué mirar si algo falla

- **No encuentra nada**: ¿la persona es miembro de la bandeja? Los administradores ven todas.
- **Error 422 `query_too_short`**: menos de 2 letras que no son un número.
- **Error 429**: más de 30 búsquedas por minuto de la misma persona.
- Los índices son `messages_search`, `attachments_search`, `contacts_*_trgm` y `contact_identities_external_prefix` (migración `20261224100000_search.sql`).
