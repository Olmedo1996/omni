# Informes: cómo probarlos en local

> Estado en omni: spec 0033. Sin flag. **Informes** lo ven administradores y supervisores; **Mis métricas** lo ve todo el mundo.

Qué trae:

- **Ahora**: abiertas, sin atender (sin respuesta de una persona o con el cliente esperando), sin asignar, pendientes y pospuestas. Se refresca cada 30 s mientras la pestaña está visible.
- **Resumen de un rango** (últimos 7, 30, 90 días o un año, en la zona horaria de la empresa): conversaciones nuevas, resueltas y reabiertas, mensajes recibidos y enviados, primera respuesta, tiempo de resolución y espera del cliente. Los tiempos muestran la media y la mediana. Cada tarjeta compara con el periodo anterior del mismo largo y dice por qué fecha cuenta.
- **Gráfico** de la métrica elegida, por día, semana o mes, con su CSV.
- **Filtros**: bandeja, equipo, agente y «Solo horario laboral» (cuenta solo las horas dentro del horario de cada bandeja). Viven en la dirección: un informe se puede compartir.
- **Pestañas Agentes, Equipos y Bandejas**: quién tiene qué ahora (agentes con su estado: en línea, ocupado, desconectado) y una tabla del rango, ordenable por cualquier columna, con **Descargar CSV**.
- **Mis métricas**: las mismas tarjetas, solo con lo que hizo quien pregunta.

Cómo se cuentan:

- Las respuestas automáticas, las de reglas y las notas internas **no** cuentan como respuesta: la primera respuesta es la primera de una persona.
- Un cambio cuenta el día en que pasó, en la zona horaria de la empresa. Los días se recalculan cada 30 s («Actualizado hace…»).
- Al instalar la migración, los informes se rellenan con las conversaciones y mensajes que ya existían.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
2. Necesitas una bandeja con mensajes. Lo más rápido es WhatsApp con el Meta falso: sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y crea la bandeja.
3. Manda dos mensajes de clientes distintos:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"José Pérez","text":"Hola, ¿dónde está mi pedido?"}'
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550002","name":"Ana","text":"Quiero cambiar la dirección"}'
   ```

## Paso 1 · Lo de ahora y el resumen

1. Menú **Informes**. En **Ahora** se ven las 2 conversaciones abiertas y sin atender.
2. Abre la conversación de José, respóndele y resuélvela. Vuelve a **Informes**: en hasta 30 s, **Sin atender** baja a 1.
3. Espera a que el texto de arriba diga «Actualizado hace…» con la hora nueva (como mucho 30 s): **Conversaciones nuevas** sube en 2, **Resueltas** en 1 y **Primera respuesta** muestra el tiempo que tardaste, con su mediana.
4. Pulsa la tarjeta **Mensajes recibidos**: el gráfico cambia a esa métrica. Cambia **Rango** a «Último año»: el gráfico se agrupa por semana; elige «Por mes».
5. Copia la dirección de la página y ábrela en otra pestaña: rango, métrica y agrupación siguen.

## Paso 2 · Filtros y horario laboral

1. Filtra por la bandeja de WhatsApp y después por un agente: las tarjetas cambian. Con dos filtros a la vez la consulta lee los hechos sin agregar (algo más lenta).
2. En **Ajustes → Bandejas → (tu bandeja) → Horario**, pon un horario que no incluya la hora actual. Manda otro mensaje y respóndelo.
3. Marca **Solo horario laboral**: la primera respuesta de esa conversación cuenta 0 s (pasó fuera de horario). Sin marcar, cuenta el tiempo real.

## Paso 3 · Tablas y CSV

1. Pestaña **Agentes**: arriba los agentes con su estado y cuántas tienen ahora; abajo la tabla del rango. Ordena por **Resueltas**.
2. **Descargar CSV**: baja `omni-agents-<desde>-<hasta>.csv`. Los tiempos van en segundos; ábrelo en una hoja de cálculo.
3. Repite en **Equipos** y **Bandejas**. Una bandeja archivada sale marcada «ya no está».

## Paso 4 · Permisos

1. Invita a un agente (**Ajustes → Miembros**, rol Agente) y entra con él.
2. En su menú está **Mis métricas** y no **Informes**. Si abre `/reports` a mano, ve «No se pudo cargar.» (el servidor responde 403).
3. Que responda y resuelva una conversación: en **Mis métricas** ve sus números, no los del resto.

## Qué mirar si algo falla

- **«Aún sin calcular»** o números que no cambian: el job `analytics.rollup` corre en el worker cada 30 s. ¿Está corriendo el worker (`make dev` lo arranca)?
- **Error 503 `report_timeout`** («Tardó demasiado»): la consulta pasó de 5 s. Prueba un rango más corto o menos filtros.
- **Error 429**: más de 60 consultas por minuto de la misma persona.
- **Error 422 `invalid_range`**: un rango de más de 366 días o con días en el futuro.
- **Cambié la zona horaria de la empresa**: los días se recalculan solos en la siguiente pasada del job.
