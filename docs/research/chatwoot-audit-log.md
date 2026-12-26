# Chatwoot: registro de auditoría (para la spec 0050)

> Fuente: documentación pública de Chatwoot (guía de usuario "Audit Logs" y referencia de la API `GET /api/v1/accounts/{account_id}/audit_logs`), leída el 2026-12-25. El código de esta función está en `enterprise/` de Chatwoot y no se leyó.

## Qué hace
- Es una función **Enterprise**: en la edición libre no existe.
- **Ajustes → Registro de auditoría**: una tabla con tres columnas, *Actividad* (quién hizo qué, por nombre o correo), *Hora* e *IP*. Se recorre con paginación; la propia guía sugiere buscar con Ctrl+F.
- Registra: cambios de estado y disponibilidad de usuarios, inicio y cierre de sesión, invitaciones y cambios de rol; cambios de la cuenta; crear, editar y borrar reglas de automatización, macros, bandejas (y sus miembros), webhooks y equipos (y sus miembros).
- La API filtra por texto (nombre o correo de quien actuó), tipo de registro, rango de fechas y orden. Cada entrada trae el objeto, la acción (`create`, `update`, `destroy`), los cambios (`audited_changes`), el usuario, un identificador de petición y la IP, enmascarada a la red salvo que se active otra función.

## Problemas que vemos
1. **Pago y aparte**: un equipo pequeño autoalojado no puede saber quién cambió una regla o borró una bandeja.
2. **Sin búsqueda real en la pantalla**: Ctrl+F sobre la página visible.
3. **Cambios genéricos**: `audited_changes` copia columnas del modelo; puede incluir datos que no hace falta guardar y no siempre dice qué significan.
4. **Sin actores no humanos claros**: la documentación no dice si quedan las acciones de la API, de las reglas o de la IA.
5. **Sin retención documentada** ni exportación.

## Qué hace omni distinto (spec 0050)
- Incluido en todas las instalaciones, para administradores.
- Eventos elegidos con nombre propio (`inbox.member_added`) y textos legibles, no columnas copiadas; los secretos solo dicen "cambió".
- Actores: persona, clave de API, regla de automatización, asistente de IA o sistema.
- Filtros por persona, tipo de evento, objeto y fechas; exportación CSV; retención configurable (365 días por defecto).
- Solo se agrega: la base rechaza modificar o borrar un registro, salvo el borrado por retención.
- Se escribe en la misma transacción que el cambio: si el cambio no se guarda, el registro tampoco.
