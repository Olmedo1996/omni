# 0010 · Plan técnico
ADRs: 0003, 0006, 0007, 0008, 0016, 0025, 0040. Sin dependencias nuevas.

- **Capas del módulo `channels`:** `domain` (evento, firma, errores), `app` (puertos + `Receive`/`Process`/`GiveUp`), `adapters/{postgres,jobs,http}`, `module.go`. El paquete raíz reexporta con alias lo que usa `bootstrap`.
- **Puertos a otros módulos** (`Resolver`, `Contacts`) implementados en `bootstrap/channel_ports.go`, igual que `contact_connections.go`: `channels` no importa internos de otros módulos.
- **Ruta pública:** `bootstrap.API.Public` monta fuera del grupo autenticado (sin sesión/CSRF/IP-limit).
- **Verificado al implementar:** `ON CONFLICT DO NOTHING RETURNING` devuelve `ErrNoRows` en duplicado y la transacción sigue usable (e2e ×10 en paralelo, con `-race`); `TestTenantJobs` se generaliza con `Job.NoEmail` (verificado localmente sin Mailpit).
