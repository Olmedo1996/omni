# Asignación automática: cómo probarla en local

> Estado en omni: spec 0027. Sin flag: el interruptor de cada bandeja hace de marca.

Cuando una conversación queda abierta y sin dueño en una bandeja con asignación automática, omni se la da sola a una persona:

- **A quién**: a la persona conectada y «En línea» con menos conversaciones activas (abiertas o pendientes) en toda la empresa. A igual carga, a quien hace más que no recibe una.
- **Qué reparte primero**: lo más urgente y, dentro, lo que más espera. Lo que lleva más de 7 días sin actividad no se reparte.
- **Límite**: cada bandeja puede fijar un máximo por persona, contando sus abiertas y pendientes en esa bandeja.
- **Conectado** quiere decir con la app abierta en los últimos 90 s. Quien cierra la app deja de recibir, aunque siga «En línea».
- **Ocupado** conserva lo que tiene y no recibe nuevas. **Desconectado** tampoco recibe.

Si nadie puede recibirla, la conversación espera con su motivo («nadie conectado», «todos en su límite», «el equipo no reparte», «sin actividad hace más de 7 días», «solo queda quien la devolvió») y se reparte en cuanto alguien queda libre. «Tomar» a mano sigue igual.

## Paso 0 · Dos personas y una bandeja

1. `make dev` y entra con `dev@omni.local` en una ventana normal.
2. **Ajustes → Miembros**: invita a un agente con otro correo. Abre el correo en Mailpit (http://localhost:8025), crea la cuenta desde el enlace **en una ventana privada** y entra con ella. Deja esa ventana abierta en **Bandeja**: así el agente cuenta como conectado.
3. Prepara un canal falso que reciba mensajes:
   - WhatsApp: en `.env`, `WHATSAPP_ENABLED=true` y `WHATSAPP_GRAPH_BASE_URL=http://127.0.0.1:9099`; en otra terminal, `make whatsapp-fake` ([WHATSAPP_CLOUD_API.md](../channels/WHATSAPP_CLOUD_API.md), paso 0).
   - O Telegram: `make telegram-fake` ([TELEGRAM.md](../channels/TELEGRAM.md), paso 0).
4. Con `dev@omni.local`, crea una bandeja nueva de ese canal y marca **solo al agente** como miembro. Las bandejas nuevas vienen con la asignación automática activada; las que ya existían, no.

## Paso 1 · Ajustes de la bandeja

1. Abre la bandeja → pestaña **Asignación**.
2. «Asignar conversaciones automáticamente» está marcado. **Máximo por agente** vacío quiere decir sin límite.
3. En **Quién recibe** aparece el agente con «Recibe automáticamente». Quitar esa marca lo saca del reparto de esta bandeja sin sacarlo de la bandeja.
4. Más abajo está la **Cola de asignación** (administradores y supervisores): quién está en línea, si tiene la app abierta, cuántas activas tiene aquí y en total, y las conversaciones en espera con su motivo. Se actualiza sola cada 15 s; **Actualizar** la refresca ya.

Un agente ve la pestaña en solo lectura y sin la cola.

## Paso 2 · Llega una conversación

1. Simula que escribe un contacto:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"Elena","text":"Hola"}'   # WhatsApp
   curl -X POST localhost:9098/_fake/inbound -d '{"from":5550001,"name":"Elena","text":"Hola"}'            # Telegram
   ```
2. En la ventana del agente, filtro **Mías**: la conversación aparece sola, sin que nadie la tome.

## Paso 3 · Ocupado y la cola

1. En la ventana del agente, abre el menú de la cuenta (abajo a la izquierda). Arriba está la disponibilidad: elige **Ocupado**. El punto del avatar pasa a ámbar. También se cambia desde la paleta (Ctrl/⌘ + K, «Cambiar disponibilidad: …»).
2. Simula otro contacto (cambia `from` y `name`).
3. Con `dev@omni.local`, en la pestaña **Asignación**: la conversación nueva espera con el motivo «nadie conectado» y el agente sale como Ocupado. En la lista de la bandeja, filtro **Sin asignar**, la fila dice «En espera: nadie conectado».
4. El agente vuelve a **En línea**: la conversación le llega sola en unos segundos.

## Paso 4 · Otras reglas

- **Límite**: pon **Máximo por agente** en 1 y guarda. Con una conversación ya suya, la siguiente espera con «todos en su límite». Al resolver la que tiene, le llega la siguiente.
- **Cerrar la app**: cierra la ventana del agente. Pasados unos 90 s ya no cuenta como conectado y lo nuevo espera con «nadie conectado». Al volver a abrirla, recibe lo que esperaba, lo que más espera primero.
- **Devolver a la cola**: el agente asigna una conversación suya a «Nadie». No se la vuelve a dar a él: si es el único, espera con «solo queda quien la devolvió».
- **Reabrir**: resuelve una conversación del agente, pon al agente en **Desconectado** y haz que el mismo contacto escriba de nuevo. La conversación se reabre sin dueño y entra en la cola. Con el agente en línea y conectado, la conserva.
- **Equipos**: en **Ajustes → Equipos**, «Repartir automáticamente entre los miembros». Una conversación de un equipo solo va a miembros de ese equipo; con la casilla apagada, espera con «el equipo no reparte».
- **Apagar**: desmarca «Asignar conversaciones automáticamente» y guarda. Lo nuevo queda sin asignar hasta que alguien lo tome, como antes.

## Lo que todavía no hace

- La línea de tiempo aún no se ve en la web, así que «Asignada automáticamente a…» y «Vuelve a la cola» quedan guardadas pero no se muestran.
- El cambio de disponibilidad de otra persona no llega en tiempo real: la cola lo muestra en su siguiente actualización.
- Devolver a la cola si el dueño no responde en X minutos: irá con las automatizaciones (spec 0028).
- Un límite por persona para toda la empresa: el límite es por bandeja.
