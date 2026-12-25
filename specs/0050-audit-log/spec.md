# 0050 · Registro de auditoría

**Estado:** Approved · **Módulo dueño:** audit · **Fecha:** 2026-12-25

## 1. Problema
Hoy los cambios sensibles (roles, métodos de acceso, claves de API, bandejas, reglas, ajustes de IA) solo quedan como líneas de log del servidor. Un administrador no puede ver desde el panel quién cambió algo ni cuándo, y quien no lee los logs del servidor no tiene ese dato. Chatwoot lo ofrece solo en su edición Enterprise ([investigación](../../docs/research/chatwoot-audit-log.md)).

## 2. Objetivos / No objetivos
**Objetivos**
1. Un **registro por empresa**, solo de agregar, de las acciones de configuración y seguridad: quién, qué, sobre qué objeto, cuándo y desde qué IP.
2. **Ajustes → Registro de auditoría** para administradores, con filtros (persona, tipo de evento, objeto, fechas), paginación y exportación CSV.
3. Actores claros: persona, clave de API, regla, asistente de IA o sistema.
4. Retención configurable; el borrado por retención es lo único que borra.

**No objetivos (por ahora)**
- Registrar cada mensaje o cambio de conversación (ya están en la línea de tiempo de la conversación).
- Inicio y cierre de sesión por empresa: la sesión es de la persona, no de la empresa; quedan en sus dispositivos (spec 0046).
- Envío a un SIEM externo (los webhooks de la spec 0043 pueden sumar el evento más adelante).

## 3. Actores, tenant y permisos
- **Admins** (`audit.read`, nuevo) leen y exportan el registro de su empresa. Supervisores y agentes no lo ven.
- Nadie lo edita ni lo borra desde la app. La base rechaza `UPDATE` y `DELETE` sobre la tabla, salvo el borrado por retención.
- Cada fila lleva `tenant_id`; RLS como en la spec 0002.

## 4. Flujos
### Principal
1. Un admin cambia el rol de Ana a supervisora.
2. En la misma transacción, el módulo de miembros escribe `member.role_changed` con actor, objeto (Ana) y cambio (`role: agent → supervisor`).
3. El admin abre **Ajustes → Registro de auditoría** y ve «Bruno cambió el rol de Ana de agente a supervisor», la hora, la IP y el detalle.

### Alternativos y errores
- Si el cambio falla o se revierte, el registro no queda (misma transacción).
- Una acción de una clave de API figura con el nombre de la clave; una de una regla, con el nombre de la regla; una del sistema (re-cifrado, salud), como «Omni».
- Un campo secreto (clave de proveedor, secreto de cliente) figura como «cambió», nunca su valor.

## 5. Reglas de dominio
- Eventos con nombre `objeto.acción` de una lista cerrada (§8); uno desconocido es un error de programación (test).
- `changes`: solo los campos que el evento declara, como `[antes, después]`; un campo marcado secreto se guarda como `"changed"`.
- `actor_label` y `target_label`: el nombre en ese momento, para que el registro se lea aunque el objeto ya no exista.
- IP: la del cliente según los proxies de confianza, enmascarada (IPv4 a /24, IPv6 a /48) salvo `AUDIT_FULL_IP=true`.
- Retención: `AUDIT_RETENTION_DAYS` (por defecto 365, entre 30 y 3650).

## 6. Concurrencia e idempotencia
- Se escribe en la transacción del cambio; no hay doble escritura.
- El borrado por retención corre en lotes por empresa y solo toca filas más viejas que el plazo.

## 7. API
- `GET /api/v1/audit-log?actor_id&action&target_type&target_id&from&to&cursor&limit`: entradas, más nuevas primero (cursor por `(at, id)`).
- `GET /api/v1/audit-log/actions`: la lista de tipos de evento con su texto, para el filtro.
- `GET /api/v1/audit-log/export?…mismos filtros`: CSV, hasta 50 000 filas.
- Límite de lecturas por persona.

## 8. Datos
- `audit_events`: `id, tenant_id, at, actor_type (user|api_key|rule|assistant|system), actor_id NULL, actor_label, action, target_type, target_id NULL, target_label, changes jsonb, ip inet NULL, user_agent, request_id`. Índices `(tenant_id, at DESC, id DESC)`, `(tenant_id, actor_id, at)`, `(tenant_id, target_type, target_id, at)`.
- Disparador que rechaza `UPDATE` y `DELETE` salvo con `omni.audit_purge = 'on'` en la transacción, que solo pone el borrado por retención.
- Eventos de la primera entrega: miembros (invitado, invitación revocada, rol cambiado, quitado, MFA restablecido), acceso (ajustes de acceso, proveedores SSO), claves de API (creada, revocada), webhooks (creado, editado, borrado, secreto rotado), bandejas (creada, editada, archivada, restaurada, credenciales, token de webhook rotado, miembros), equipos (creado, editado, borrado, miembros), reglas (creada, editada, borrada, encendida/apagada), macros (creada, editada, borrada), SLA (creada, editada, archivada), atributos (creado, editado, borrado), IA (proveedor, modelo, prompts, asistente), base de conocimiento y centro de ayuda (ajustes), chat web (ajustes, secreto visto o rotado), satisfacción (ajustes), contactos (unidos, deshechos), acciones masivas (aplicadas), datos (informe exportado).

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (v4.21.0) | omni | Por qué cambia |
|---|---|---|---|
| Disponibilidad | Enterprise | Todas las instalaciones | Saber quién cambió qué no es un extra |
| Cambios | Columnas del modelo | Campos declarados por evento, secretos como «cambió» | Legible y sin datos de más |
| Búsqueda | Ctrl+F en la página | Filtros por persona, evento, objeto y fechas; CSV | Encontrar algo de hace meses |
| Actores | Usuarios | Personas, claves de API, reglas, IA, sistema | Cada cambio tiene autor |
| Borrado | No documentado | Solo por retención, la base rechaza lo demás | Un registro que se puede borrar no prueba nada |

## 9. UX
- **Ajustes → Registro de auditoría** (solo admins): tabla con «Quién», «Qué», «Cuándo» e «IP»; cada fila abre el detalle con los cambios antes y después.
- Filtros: persona (incluye «Omni» y claves de API), tipo de evento, fechas; botón **Exportar CSV**.
- Desde la página de un miembro, una bandeja o una regla: enlace «Ver en el registro» con el filtro puesto.
- Textos es/en, pantalla a demanda.

## 10. Observabilidad
- Métricas: `omni.audit.recorded{action}`, `omni.audit.purged`.
- Los logs actuales de esos eventos se mantienen.

## 11. Tests
- Unitarios: lista cerrada de eventos, secretos redactados, IP enmascarada.
- Integración: un cambio escribe su evento con actor e IP; un cambio que falla no lo escribe; el disparador rechaza `UPDATE`/`DELETE`; el borrado por retención respeta el plazo.
- Aislamiento: la empresa A nunca lee eventos de B (operaciones, tabla y job en la suite).
- E2E: cambiar un rol y verlo en el registro, filtrar y exportar.

## 12. Criterios de aceptación
- [ ] Cambiar un rol, crear una clave de API o editar una regla deja su evento con actor, objeto, cambios, hora e IP.
- [ ] Un agente o supervisor recibe 403 en la API y no ve la pantalla.
- [ ] Ninguna consulta de la app puede modificar o borrar un evento.
- [ ] Un secreto nunca aparece en el registro.

## 13. Rollout
Sin flag. La tabla empieza vacía: no se rellena con eventos viejos.

## 14. Clarificaciones
- P: ¿Quién aprueba las recomendaciones? → R: Diego pidió que las revise y apruebe yo y siga a desarrollo (2026-12-24). Revisadas el 2026-12-25:
  1. Incluido para todos, solo admins lo leen.
  2. Eventos con nombre propio de una lista cerrada; cambios solo de los campos declarados.
  3. Escritura en la misma transacción del cambio.
  4. La base rechaza modificar o borrar, salvo la retención.
  5. Retención de 365 días por defecto, configurable.
  6. IP enmascarada por defecto. **Ajustada:** con `AUDIT_FULL_IP=true` se guarda entera, porque una instalación propia puede necesitarla para investigar.
  7. Sin inicio de sesión por empresa en esta entrega (la sesión es de la persona).
  8. Exportación CSV hasta 50 000 filas.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- Escritura: `internal/platform/audit.Record` en la transacción del cambio, con el actor de la sesión o de la clave de API (o `WithActor` para reglas, asistente y sistema) y la IP y el navegador que guarda el middleware `httpx.ClientInfo` detrás de los proxies de confianza. Sin transacción (los repositorios falsos de los tests unitarios) no escribe nada y cuenta `omni.audit.skipped`.
- `changes` se guarda como `{campo: {old, new}}` (y `{changed: true}` para un secreto) en vez de `[antes, después]`: la pantalla y el CSV lo leen más fácil. `DiffValues` compara dos valores por su forma JSON y deja solo los campos que cambiaron.
- Ajustada la lista de eventos: «bandeja restaurada» no existe en omni (una bandeja archivada no vuelve); en su lugar entran `inbox.disconnected` e `inbox.reconnected`. Se agregaron `rule.activated`/`rule.deactivated`, `sla.restored`, `ai.model_updated` y `ai.prompt_reset`.
- «Informe exportado» queda fuera: los informes se exportan en el navegador, el servidor no se entera. Entra cuando la exportación pase al servidor.
- Las acciones masivas se registran solo si cambiaron algo, en su propia transacción después de procesar cada conversación; si esa escritura falla, la respuesta sale igual y queda un error en el log.
- De un contacto unido solo se guardan los nombres de los campos y los ids: el registro dura más que un borrado de datos personales.
- El disparador también deja borrar cuando la empresa ya no existe (borrado en cascada) y rechaza `TRUNCATE`.
- «Ver en el registro» está en el detalle de una bandeja y en la página de reglas; los miembros no tienen página propia, así que se filtra desde el registro.
