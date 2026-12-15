# Acciones masivas y siguiente conversación: cómo probarlas en local

> Estado en omni: spec 0026. Sin flag: aparecen para todos los roles.

- **Acciones masivas**: marcas varias conversaciones de la lista y les aplicas lo mismo de una vez: resolver, reabrir, asignar (a ti, a una persona o a nadie), pasar a un equipo o a ninguno, añadir o quitar etiquetas, cambiar la prioridad o aplicar una macro. Hasta 100 a la vez.
- **Siguiente conversación**: al resolver la conversación abierta se abre la siguiente de la lista. Viene activada; se apaga en el menú de tu cuenta.

Cada conversación se cambia por separado, con las mismas reglas que si lo hicieras a mano: si una no se puede, las demás siguen. Al terminar ves cuántas cambiaron, cuántas ya estaban así y cuáles no se pudieron, con el motivo. Las que fallaron quedan seleccionadas para reintentar o corregir.

## Paso 0 · Preparar varias conversaciones

Necesitas tres o más conversaciones abiertas en una bandeja de la que seas miembro. Con WhatsApp falso:

1. En `.env`: `WHATSAPP_ENABLED=true` y `WHATSAPP_GRAPH_BASE_URL=http://127.0.0.1:9099`. En otra terminal: `make whatsapp-fake`.
2. `make dev` y entra con `dev@omni.local`.
3. Crea la bandeja de WhatsApp con los datos que imprime el fake y márcate como miembro ([WHATSAPP_CLOUD_API.md](../channels/WHATSAPP_CLOUD_API.md), paso 0).
4. Simula que escriben tres contactos distintos:
   ```bash
   for n in 1 2 3; do
     curl -X POST localhost:9099/_fake/inbound -d "{\"from\":\"549115555000$n\",\"name\":\"Contacto $n\",\"text\":\"Hola\"}"
   done
   ```

Con Telegram falso sirve igual ([TELEGRAM.md](../channels/TELEGRAM.md), paso 0).

## Paso 1 · Seleccionar

1. En **Bandeja**, pasa el ratón por una fila: aparece la casilla a la izquierda. Márcala. Desde ese momento todas las casillas quedan visibles y arriba aparece la barra con «1 seleccionada».
2. **Shift + clic** en otra casilla marca todo el rango entre las dos.
3. **Seleccionar las cargadas** (en la barra) marca todo lo que está cargado en la lista, hasta 100, y lo dice.
4. Con el teclado: `j` y `k` para moverte, `x` marca o desmarca la fila enfocada (o la conversación abierta), `Esc` quita la selección. `?` muestra los atajos.
5. **Ctrl/⌘ + K** con algo seleccionado: arriba de la paleta están las acciones «Seleccionadas (N): …».

## Paso 2 · Aplicar una acción

1. Con las tres marcadas, pulsa **Resolver** en la barra. Pide confirmación con el número («¿Resolver 3 conversaciones?»). **Aplicar**.
2. La barra muestra «Aplicando…» y luego «3 cambiadas». Las filas salen de la lista porque ya están resueltas.
3. Ve al filtro **Resueltas**: el botón principal de la barra pasa a ser **Reabrir**. Selecciónalas y reábrelas.
4. **Acciones** abre el resto. Asignar, Equipo, Prioridad y Macro muestran su lista dentro del mismo menú; **Volver** regresa. Prueba **Prioridad → Alta** y luego otra vez lo mismo: la segunda vez dice «3 ya estaban así».
5. **Añadir etiquetas**: escribe `vip, seguimiento` (separadas por comas) y aplica. **Quitar etiquetas** funciona igual.

Una sola conversación seleccionada se cambia sin confirmación, salvo una macro que envía mensajes.

## Paso 3 · Lo que no se pudo

- **Motivo**: asigna a una persona que no es miembro de todas las bandejas de lo seleccionado. En **Asignar** solo aparecen quienes son miembros de todas; para forzar un fallo, quita a alguien de una bandeja desde otra pestaña antes de aplicar. Sale «1 no se pudo» y **Ver cuáles** muestra el número, el contacto y el motivo («Esa persona no es miembro de su bandeja»). Esa queda seleccionada.
- **Reintentar las que faltan**: el servidor tiene 15 s por operación. Si no llega a todas, las que faltan salen «sin procesar» y la barra ofrece **Reintentar las que faltan**, que repite la misma operación: lo que ya se hizo no se vuelve a hacer y avisa «Esta operación ya se había aplicado; se muestra su resultado.».
- **Macro que envía**: crea una macro con **Enviar mensaje** (ver [la guía de macros](../replies/README.md)). Aplicarla en lote pide una confirmación aparte («¿Enviar un mensaje a 3 clientes?»). Cada mensaje sale en su conversación; míralo en `curl localhost:9099/_fake/sent`. Si una conversación no admite el mensaje (por ejemplo, la ventana de 24 h cerrada), esa sale como no aplicable con el motivo y las demás se envían.

Repetir la misma operación sin pantalla: en las herramientas del navegador (Red), busca la petición `bulk`, **Copiar como fetch** y pégala dos veces en la consola. La segunda responde `"duplicate": true` con el mismo resultado y no cambia nada. La misma clave con otras conversaciones da `409 idempotency_key_reused`.

## Paso 4 · Siguiente conversación

1. Abre una conversación y pulsa **Resolver** en la cabecera (o aplica una macro que resuelve). Se abre la siguiente de la lista; si era la última, la anterior; si no queda ninguna, vuelves a la bandeja vacía.
2. Menú de tu cuenta (abajo a la izquierda) → **Al resolver**: elige **Quedarme en la conversación**. Resuelve otra: ahora te quedas en ella.
3. La opción se guarda en este navegador. En otro navegador vuelve a estar activada.

Lo mismo pasa al resolver en lote la conversación que tienes abierta.

## Lo que todavía no hace

- Seleccionar «todas las que cumplen el filtro» sin cargarlas (solo lo cargado, hasta 100).
- Posponer en lote: todavía no hay API para posponer.
- Deshacer una operación masiva.
- La opción de siguiente conversación vive en el navegador, no en tu perfil.
