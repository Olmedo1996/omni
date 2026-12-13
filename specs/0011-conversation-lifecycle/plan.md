# 0011 · Plan técnico
Capas `domain/app/adapters/{postgres,http}` como el resto; HTTP generado con oapi-codegen (tag `conversations`). Ports a otros módulos (`Inboxes`, `Contacts`) implementados en `bootstrap/channel_ports.go`. El `Sink` de `channels` (spec 0010) crea la conversación al aceptar un mensaje. Sin dependencias nuevas.
Verificado al implementar: `pg_advisory_xact_lock(hashtextextended(...))` dentro de la transacción de `tx.WithTenant`; `INSERT … ON CONFLICT` del contador por empresa sin deadlock (una sola fila por empresa, orden de bloqueo: par → contador → fila).
