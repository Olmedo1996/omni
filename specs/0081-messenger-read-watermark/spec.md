# 0081 · Leído en Messenger por marca de tiempo

**Estado:** Approved · **Módulo dueño:** channels (el aviso de Meta); conversations (los estados) · **Depende de:** 0012, 0051 · **Fecha:** 2027-01-02

## 1. Problema
Messenger no dice qué mensaje leyó el cliente: manda «leyó todo hasta esta hora» (`watermark`). Omni contaba esos
avisos y los ignoraba, así que los mensajes de Messenger nunca pasaban a «Leído». Era lo último pendiente de la spec
0051 y uno de los puntos que Diego pidió terminar (2027-01-02). La
[investigación](../../docs/research/chatwoot-instagram-messenger.md#lecturas-por-marca-de-tiempo-spec-0081)
resume lo que hace Chatwoot.

## 2. Objetivos / No objetivos
**Objetivos**
1. Un aviso de lectura de Messenger marca «Leído» todos los mensajes que omni le mandó a ese contacto por esa página
   hasta esa hora.
2. Lo mismo para un aviso de entrega que trae solo la marca de tiempo, sin ids.

**No objetivos**
- Avisar a Meta que el equipo leyó al cliente (`mark_seen`).
- Instagram: ya manda el id del mensaje leído.

## 3. Actores, tenant y permisos
Nadie: llega por el webhook de la bandeja. El tenant sale del token de la URL, como todo webhook (0010).

## 4. Flujos
1. El equipo responde dos veces por Messenger; los dos mensajes quedan «Entregado».
2. El cliente abre la conversación; Meta manda `read.watermark`.
3. Los dos mensajes pasan a «Leído» y la conversación se actualiza en vivo.

## 5. Reglas
- Solo los mensajes salientes de omni (no notas) con id de Meta, del mismo contacto y la misma conexión, creados entre
  30 días antes de la marca y la marca.
- Los estados solo avanzan (0012): uno ya leído no cambia y un aviso viejo no hace nada.
- Una marca posterior al reloj de omni se toma como ahora: no marca lo que se envíe después.
- Un aviso sin marca de tiempo se descarta y se cuenta.

## 6. Concurrencia e idempotencia
El aviso es un recibo más (0010): su id es contacto, estado y marca, así que un reintento de Meta no se procesa dos
veces. La actualización es un solo `UPDATE` que solo avanza estados; dos avisos a la vez dejan el mismo resultado.

## 7. Contratos
Sin cambios en la API. El evento interno `InboundEvent` suma `up_to` (estado sin id de mensaje).

## 8. Datos
Sin tablas ni migraciones.

## 9. UX
Los mensajes muestran «Leído» como en WhatsApp. El Meta falso local suma `POST /_fake/read`.

## 10. Observabilidad y auditoría
`omni.meta.webhook.events{kind}` cuenta `read_up_to` y `delivered_up_to`.

## 11. Tests
- Unidad: el aviso de lectura sin id se vuelve un estado «hasta»; la validación pide delivered o read y ningún id.
- Integración: dos respuestas, una lectura hasta la hora entre ellas marca solo la primera; un aviso viejo no cambia
  nada; uno posterior marca la segunda; el mensaje de otro contacto no cambia.

## 12. Criterios de aceptación
- [ ] Dado un cliente que lee la conversación en Messenger, las respuestas anteriores muestran «Leído».
- [ ] Dado un mensaje enviado después de la lectura, sigue «Entregado».

## 13. Rollout
Directo. Omni ya suscribe `message_reads` al crear la bandeja (0051).

## 14. Clarificaciones
- P: ¿Buscar la conversación del contacto, como Chatwoot? → R: no: Chatwoot toma la primera conversación del contacto,
  aunque sea vieja o de otra bandeja. Omni marca por contacto y conexión, en todas sus conversaciones de esa página.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- `meta.Parse` arma el estado «hasta» y `conversations.ApplyDeliveryUpTo` lo aplica.
- Para probar: [guía de Messenger e Instagram](../../docs/guides/channels/MESSENGER_INSTAGRAM.md), paso 11.
