# SLA: cómo probarlo en local

> Estado en omni: spec 0034. Sin flag. **Automatización e IA → SLA** lo ven los administradores; aplicar o quitar un SLA en una conversación pueden administradores y supervisores.

Qué trae:

- **Políticas** con hasta tres objetivos: **primera respuesta**, **siguiente respuesta** (cada vez que el cliente vuelve a escribir después de una respuesta) y **resolución**. Cada uno entre 1 minuto y 30 días, en minutos u horas, y la opción **Solo horario laboral** (cuenta solo dentro del horario de la bandeja).
- **Cómo se aplica**: con una regla de automatización (acción **Aplicar SLA**) o a mano desde el menú **SLA** de la conversación. Editar una política no cambia las conversaciones que ya la tienen.
- **Etiqueta** en la lista y en la cabecera con el objetivo más urgente: gris si falta mucho, ámbar si vence en menos de 15 min, roja si venció. Se actualiza cada minuto sin recargar.
- **Filtro «SLA en riesgo»** en la bandeja, ordenado por lo que vence antes.
- **Pendiente o pospuesta** pausa la resolución. **Resolver** termina el SLA; **reabrir** empieza uno nuevo de la misma política.
- **Incumplido**: se registra una vez, avisa (campana, push y correo según tus preferencias) a quien la tiene asignada o, sin dueño, a supervisores y admins de la bandeja, y dispara las reglas con el evento **Se incumple un objetivo del SLA**.
- **Informes → SLA**: cumplimiento de los SLA terminados, incumplimientos, conversaciones con SLA y la lista de los últimos incumplimientos, con CSV.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local`.
2. Necesitas una bandeja con mensajes. Lo más rápido es WhatsApp con el Meta falso: sigue el [paso 0 de la guía de WhatsApp](../channels/WHATSAPP_CLOUD_API.md) (`make whatsapp-fake`) y crea la bandeja.

## Paso 1 · Crear una política

1. Menú **SLA** (en Ajustes) → **Nueva política**.
2. Nombre «Soporte», **Primera respuesta** 1 minuto, **Siguiente respuesta** 2 minutos, **Resolución** 1 hora. Sin «Solo horario laboral». **Guardar**.
3. Prueba los errores: una política sin ningún objetivo muestra «Completa al menos un objetivo.»; otra con el mismo nombre, «Ya hay una política con ese nombre.».

## Paso 2 · Aplicarla con una regla

1. Menú **Automatizaciones** → **Nueva regla**: evento **Se crea una conversación**, sin condiciones, acción **Aplicar SLA** con «Soporte». Guárdala y actívala.
2. Manda un mensaje de un cliente nuevo:
   ```bash
   curl -X POST localhost:9099/_fake/inbound -d '{"from":"5491155550001","name":"José Pérez","text":"Hola, ¿dónde está mi pedido?"}'
   ```
3. En la bandeja, la conversación muestra en hasta 15 s la etiqueta «1.ª resp. 1 min» en ámbar. Al minuto pasa a roja «1.ª resp. vencida…» y después «1.ª resp. incumplida».
4. Si la conversación tiene dueño, le llega el aviso «Se incumplió un objetivo del SLA» en la campana. Si no tiene, les llega a los supervisores y admins miembros de la bandeja.

## Paso 3 · Reaccionar con una regla

1. Nueva regla: evento **Se incumple un objetivo del SLA**, condición **Objetivo del SLA incumplido** es «Primera respuesta», acción **Cambiar prioridad** a «Urgente».
2. Repite el paso 2.3 con otro cliente (`"from":"5491155550002"`): cuando vence la primera respuesta, la conversación pasa a urgente. El historial de la regla dice qué hizo.

## Paso 4 · A mano, siguiente respuesta y pausa

1. Abre una conversación sin SLA. Menú **SLA** → elige «Soporte». Los tres objetivos aparecen en el menú con su estado.
2. Responde: la primera respuesta queda **Cumplido**. Manda otro mensaje del cliente: empieza la **siguiente respuesta** (2 min).
3. Pon la conversación en **Pendiente**: la resolución dice **En pausa** en el menú.
4. **Quitar SLA** en el menú: la etiqueta desaparece. Como agente (sin ser supervisor) el menú no deja aplicar ni quitar.

## Paso 5 · SLA en riesgo e informe

1. En la bandeja, filtro **SLA en riesgo**: solo las conversaciones con un objetivo vencido o que vence en menos de 15 min y que siguen esperando a la empresa. Responde una: sale de la lista.
2. Resuelve un par de conversaciones con SLA. Menú **Informes** → pestaña **SLA**: cumplimiento (de los terminados), incumplimientos y la lista de los últimos, con enlace a cada conversación. **Descargar CSV**.

## Paso 6 · Archivar

1. En **SLA**, archiva «Soporte». Las conversaciones que ya la tienen la conservan hasta resolverse; la regla del paso 2 queda marcada como rota y deja de aplicarla.
2. **Mostrar archivadas** → **Restaurar**.

## Qué mirar si algo no se ve

- La etiqueta aparece hasta 15 s después de aplicar o de un cambio: los vencimientos los calcula el job `sla.check`. Mira los logs del worker.
- Las métricas `omni.sla.misses` cuentan los incumplimientos por objetivo.
