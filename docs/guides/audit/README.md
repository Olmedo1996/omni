# Registro de auditoría (spec 0050)

Quién cambió qué en los ajustes de la empresa, cuándo y desde dónde. Solo lo ven los
administradores, en **Ajustes → Registro de auditoría**.

## Qué se registra

Cada cambio se escribe en la misma transacción que el cambio: si el cambio falla, no queda
nada. Entran los cambios de:

- Empresa, miembros (invitaciones, roles, quitar, restablecer dos pasos) e inicio de sesión
  (ajustes y proveedores SSO).
- Claves de API y webhooks (creados, editados, borrados, secretos rotados).
- Bandejas (creada, editada, archivada, desconectada, reconectada, credenciales, token del
  webhook, miembros, chat web y su secreto), equipos y sus miembros.
- Reglas (creada, editada, borrada, encendida, apagada), macros compartidas, políticas de SLA y
  atributos.
- IA (proveedores, modelos, instrucciones, ajustes y asistente), centro de ayuda, encuesta de
  satisfacción, uniones de contactos y acciones masivas que cambiaron algo.

Cada entrada guarda quién (una persona, una clave de API, una regla, el asistente o «Omni»),
qué, sobre qué objeto, los campos antes y después, la hora, la IP y el navegador. Un secreto
(clave de proveedor, secreto de cliente, credenciales) figura como «cambió», nunca su valor. De
un contacto solo se guardan los nombres de los campos, no sus datos.

La base rechaza modificar o borrar una entrada, también al dueño de la base. Solo la retención
borra.

## Ajustes de la instalación

| Variable | Por defecto | Qué hace |
|---|---|---|
| `AUDIT_RETENTION_DAYS` | `365` | Días que se guarda el registro (entre 30 y 3650). Una tarea diaria borra lo más viejo. |
| `AUDIT_FULL_IP` | `false` | `true` guarda la IP entera; por defecto se guarda enmascarada (IPv4 hasta /24, IPv6 hasta /48). |

## Probarlo en local

0. Levanta el entorno como siempre (`make dev`) y entra con el usuario de desarrollo.
1. Ve a **Ajustes → Miembros** y cambia el rol de alguien (o invita a una persona).
2. Abre **Ajustes → Registro de auditoría**: la primera fila dice quién lo hizo, qué cambió, la
   hora y la IP. Haz clic en el evento para ver el detalle con «Antes» y «Después».
3. Ve a **Ajustes → Integraciones**, crea una clave de API y vuelve al registro: aparece «Creó
   una clave de API»; el secreto no está en el detalle.
4. Filtra por **Evento**, por **Persona** o por fechas; la dirección de la página guarda los
   filtros. **Exportar CSV** descarga lo filtrado (hasta 50 000 filas).
5. Desde una bandeja o desde **Reglas**, el enlace **Ver en el registro** abre el registro ya
   filtrado.
6. Entra como agente o supervisor: el menú no muestra el registro y la API responde 403.
7. Comprueba que la base no deja tocarlo:
   `psql "$DATABASE_URL" -c "DELETE FROM audit_events"` responde `audit_events is append-only`.

## API

- `GET /api/v1/audit-log?actor_id&action&target_type&target_id&from&to&cursor&limit`
- `GET /api/v1/audit-log/actions`
- `GET /api/v1/audit-log/export?…` (CSV)

Hasta 60 lecturas por minuto por persona. Una clave de API no puede leer el registro.
