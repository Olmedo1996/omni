# Embudo de ventas (spec 0060)

El embudo sigue cada venta de una etapa a la siguiente en un tablero Kanban. Cada oportunidad es de un contacto, puede venir de una conversación y guarda su valor, la fecha de cierre esperada, el responsable y sus notas. Las columnas muestran cuántas hay, cuánto suman y el valor ponderado por la probabilidad de la etapa.

## Qué hay

- **Embudo** (menú lateral, icono de tablero): el tablero del embudo por defecto, o de otro si eliges uno arriba. **Solo mías**, búsqueda por título o contacto y **Nueva oportunidad**.
- **Columnas**: una por etapa abierta, con su probabilidad, la cantidad, la suma y el ponderado. **Ganada** y **Perdida** van plegadas a la derecha con lo del mes; se despliegan con la flecha y también aceptan tarjetas.
- **Tarjeta**: título, contacto, valor, fecha de cierre (en rojo si ya pasó) y las iniciales del responsable. Un clic abre el panel lateral.
- **Panel de la oportunidad**: los datos en dos columnas, notas, **Marcar ganada**, **Marcar perdida** (pide el motivo), **Reabrir**, **Borrar**, enlaces al contacto y a la conversación, e historial de etapas.
- **Ficha del contacto** y **panel de la conversación**: sección **Oportunidades** (abiertas primero) con **Nueva oportunidad**. Desde la conversación queda ligada a ella.
- **Ajustes → Ventas → Embudos**: crear un embudo (empieza con las etapas de siempre), cambiar nombre y moneda, archivar, y editar las etapas: nombre, probabilidad, agregar, quitar y ordenar con los botones subir y bajar.
- Permisos: `deals.read` y `deals.write` para administradores, supervisores y agentes; `deals.manage` (embudos y etapas) para administradores, y se puede dar a un rol personalizado.

## Teclado

| Tecla | Hace |
|---|---|
| `N` | Nueva oportunidad |
| Flechas | Pasar de una tarjeta a otra, en la columna o entre columnas |
| `Alt` + `←` / `→` | Mover la tarjeta a la etapa anterior o siguiente |
| `Alt` + `↑` / `↓` | Subirla o bajarla dentro de su columna |
| `Enter` | Abrir la oportunidad |

Mover a **Perdida**, con el teclado o arrastrando, abre la pregunta del motivo.

## Reglas

- La primera vez que alguien de la empresa abre el embudo se crea **Ventas** con Nuevo (10 %), Calificado (25 %), Propuesta (50 %), Negociación (75 %), Ganada y Perdida. Dos pestañas a la vez crean uno solo.
- Un embudo tiene de 2 a 20 etapas; Ganada y Perdida siempre al final.
- Una etapa con oportunidades abiertas no se puede quitar ni cambiar de tipo: hay que moverlas antes.
- Si dos personas mueven la misma tarjeta, la segunda ve el aviso y el tablero al día.
- Si se fusionan contactos, la ficha del que queda muestra también las oportunidades del otro. Si se borra un contacto, sus oportunidades se borran con él.
- Archivar un embudo lo saca del tablero; sus oportunidades siguen en la ficha de cada contacto.

## Probar en local

1. `make dev` y entra con el usuario de desarrollo en la empresa demo.
2. **Contactos → Nuevo contacto**: crea «Ana Pérez». En su ficha, **Oportunidades → Nueva oportunidad**: título «Plan anual», valor `1500`, cierre mañana. Crea otras dos de `200` y `300`.
3. **Embudo**: el tablero muestra Ventas con sus seis etapas y las tres tarjetas en **Nuevo**, «3 oportunidades · US$ 2.000» y «Ponderado US$ 200».
4. Arrastra «Plan anual» a **Propuesta**: el total de la columna y el ponderado (50 %) cambian al momento.
5. Con el foco en una tarjeta, `Alt` + `→` la pasa a la etapa siguiente; `Alt` + `↓` la baja dentro de su columna.
6. Abre una tarjeta y pulsa **Marcar perdida**: elige «El precio». Despliega **Perdida**: está ahí, y el historial dice quién la marcó perdida y cuándo.
7. Abre una conversación de Ana: en el panel derecho, **Oportunidades** lista las suyas; **Nueva oportunidad** crea una ligada a esa conversación, que muestra **Ver la conversación** en su panel.
8. **Ajustes → Ventas → Embudos**: baja «Nuevo» un lugar, pon 40 % a «Propuesta», guarda, y vuelve al tablero para ver el nuevo orden y el ponderado.
9. Prueba el conflicto: abre el tablero en dos pestañas, mueve la misma tarjeta en las dos; la segunda dice «Otra persona cambió esta oportunidad».
10. **Informe** (spec 0073): en el tablero toca **Informe**. Con lo hecho arriba ves 3 creadas, 0 ganadas y 1 perdida, la tasa de cierre en 0 %, y «El precio» en **Por qué se pierden**. En **Embudo**, «Plan anual» cuenta en Nuevo y en Propuesta aunque la muevas de vuelta a Nuevo. Gana una oportunidad desde su panel, vuelve al informe y mira cómo suben **Ganadas** y la tasa. Cambia el período a **Último año** con el selector.
11. **Reglas y webhooks** (spec 0077). En **Automatización e IA → Reglas**, crea «Venta ganada»: evento **Una oportunidad cambia de etapa**, condición **Etapa de la oportunidad** en «Ventas · Ganada», acciones **Agregar nota interna** («Venta cerrada: dar la bienvenida») y **Agregar etiquetas** («cliente»). Guárdala y actívala. En **Ajustes → Integraciones**, pestaña **Webhooks**, crea uno hacia `https://webhook.site/...` (o un servidor local con `WEBHOOK_ALLOW_PRIVATE_NETWORK=true`) con los eventos de oportunidades. Gana la oportunidad creada desde la conversación de Ana: en segundos la conversación tiene la nota y la etiqueta, y el webhook recibe `deal.won` con la etapa, el valor y la moneda. Gana una oportunidad sin conversación: el webhook la recibe, la regla no corre (su historial no suma nada).

## Qué queda para más adelante

- En el informe: tiempo promedio en cada etapa, comparación con el período anterior, rango a medida y CSV.
- Reglas sobre oportunidades sin conversación, acciones que mueven la oportunidad y esperas por etapa («lleva 7 días en Propuesta»).
- Productos o líneas de una oportunidad, y varias monedas en un embudo.
