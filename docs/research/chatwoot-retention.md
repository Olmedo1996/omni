# Chatwoot v4.21.0 · Retención de datos

Revisado en `/home/claude/chatwoot` (sin `enterprise/`), solo comportamiento, para la spec 0085.

## Qué tiene
- No hay una retención que decida la cuenta: ni ajuste, ni API, ni job que borre conversaciones o archivos por edad.
- Limpieza propia, fija en código y en `config/schedule.yml`:
  - `Notification::RemoveOldNotificationJob`: borra notificaciones de más de un mes y deja 300 por usuario.
  - `Internal::RemoveStaleContactsJob`: contactos sin email, teléfono ni identificador, sin conversaciones y de más de
    30 días.
  - `Internal::RemoveOrphanConversationsJob`: conversaciones sin contacto.
  - `Internal::ExpireDataOperationFilesJob`: archivos de exportaciones e importaciones viejos.
- Borrar una conversación es a mano, de a una, con `DeleteObjectJob` en segundo plano.

## Problemas que evitamos
- Sin política de la empresa: quien necesita borrar datos viejos lo hace a mano o con scripts contra la base.
- Los jobs de limpieza borran con `delete_all` de una vez: una cuenta grande puede trabar tablas. omni borra en tandas
  con `SKIP LOCKED` y un tope diario.
- No hay registro de qué se borró ni cuándo. omni deja auditoría y la sección muestra el último pase.
- No hay forma de ver cuánto se borraría. omni cuenta antes de guardar y confirma cuando el cambio borra más.

## Qué tomamos
- Una limpieza diaria, en segundo plano, que no depende de que alguien esté conectado.
- Dejar en paz lo que sigue en uso: solo conversaciones resueltas.
