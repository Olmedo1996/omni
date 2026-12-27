# Embudo de ventas: Chatwoot y libredesk (para la spec 0060)

Referencias: Chatwoot v4.21.0 (sin leer `enterprise/`) y libredesk (fork pdf3rn). Solo comportamiento y diseño, sin código.

## Chatwoot

- No tiene embudo de ventas ni oportunidades. Lo más cercano es **Companies** (activado por defecto desde 4.x): una empresa con nombre, dominio, descripción y atributos propios, y los contactos que pertenecen a ella. No tiene etapas, valor ni fecha de cierre.
- Quien quiere un embudo usa **etiquetas** como etapas («lead», «propuesta», «ganado») y vistas guardadas por etiqueta. No hay tablero: se mueve la etiqueta a mano y no queda historial de cuánto estuvo en cada etapa.
- Hay forks y extensiones de la comunidad con un tablero Kanban de conversaciones; no son parte del producto y no se usan como referencia.
- Lo que se queja la gente en los issues: no hay forma de ver «cuánto dinero hay en juego», las etiquetas se mezclan con las de soporte y nadie sabe en qué etapa está un cliente sin abrir la conversación.

## libredesk

- Tampoco tiene embudo. Su fuerte es el diseño de formularios (paneles laterales, grillas de campos) y los atajos, que ya seguimos (spec 0057).

## Lo que hacen los CRM conocidos (comportamiento general)

- Un **embudo** con **etapas** en columnas; cada **oportunidad** es una tarjeta con título, valor, contacto, responsable y fecha de cierre esperada.
- Arrastrar una tarjeta entre columnas cambia la etapa y queda en el historial.
- Cada columna muestra cuántas tarjetas tiene y la suma de su valor; algunas, el valor ponderado por la probabilidad de la etapa.
- Dos etapas finales: **Ganada** y **Perdida** (con motivo). Las cerradas salen del tablero o quedan al final.
- Varios embudos por empresa (ventas, renovaciones) y uno por defecto.

## Qué tomamos para omni

- Embudos con etapas propias, una oportunidad ligada a un **contacto** y, si se quiere, a la **conversación** donde nació.
- Tablero Kanban con arrastrar y soltar y con teclado, totales por columna y valor ponderado.
- Ganar y perder con motivo, historial de etapas, y la oportunidad visible desde la ficha del contacto y el panel de la conversación.
- No usamos etiquetas para esto, así no se mezclan con las de soporte.
