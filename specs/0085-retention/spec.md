# 0085 · Retención de conversaciones y archivos

**Estado:** Approved · **Módulo dueño:** privacy (con conversations) · **Depende de:** 0012, 0029, 0066 · **Fecha:** 2027-01-02

## 1. Problema
omni guarda cada conversación y cada archivo para siempre. Una empresa que debe borrar datos viejos (una política
interna, una ley de protección de datos, o solo el costo del almacenamiento) hoy tiene que borrar a mano, una por una.
Chatwoot v4.21.0 tampoco tiene una retención que decida la empresa: solo limpia datos propios (notificaciones de más
de un mes, contactos vacíos, archivos de exportaciones) ([investigación](../../docs/research/chatwoot-retention.md)).
Diego eligió esta mejora cuarta de las cuatro previas al rediseño (2027-01-02).

## 2. Objetivos / No objetivos
**Objetivos**
- Un administrador decide, por empresa, cuántos días guarda las conversaciones resueltas y cuántos días los archivos.
- Una etiqueta que conserva: las conversaciones que la llevan no se borran ni pierden archivos.
- Ver cuánto se borraría hoy antes de guardar, y confirmar cuando el cambio borra más.
- Un pase diario que borra en tandas, sin trabar la base, y deja registro de qué hizo.

**No objetivos**
- Borrar contactos sin conversaciones (queda para otra mejora; hoy se fusionan o borran a mano).
- Retención por bandeja o por canal (una sola por empresa; ver §14).
- Borrar lo que ya llegó al cliente: el mensaje sigue en su teléfono o correo.
- Exportar antes de borrar (la exportación de 0066 y la API ya existen; la empresa decide).

## 3. Actores, tenant y permisos
- Ver y cambiar la retención: el permiso de administrar datos sensibles de 0066 (Administrador). El tenant sale de la
  sesión, nunca del cuerpo.
- El pase diario es un job de sistema que visita cada empresa con su propio tenant (RLS activa en cada consulta).
- Un agente o supervisor recibe `403` en las tres rutas.

## 4. Flujos
1. **Configurar:** Ajustes → Datos sensibles → Retención. Enciende «conversaciones resueltas hace más de N días»
   (30 a 3650) y/o «archivos de más de N días» (7 a 3650) y opcionalmente una etiqueta que conserva.
2. **Ver cuánto se borraría:** cuenta con los valores del formulario, sin guardar ni borrar.
3. **Guardar:** si el cambio borra más (enciende un tipo o acorta días), pide confirmación; si borra menos o lo mismo,
   guarda directo. Se aplica en el próximo pase diario.
4. **Pase diario:** por cada empresa con retención encendida, primero archivos y después conversaciones, en tandas de
   500 y hasta 20 tandas por tipo (10 000 por día y tipo; lo que quede sigue al día siguiente).
5. **Resultado:** la sección muestra cuándo corrió y cuánto borró; auditoría `privacy.retention_ran`.

## 5. Reglas
- Apagado (nulo) es el valor inicial: omni no borra nada hasta que un administrador lo enciende.
- Conversaciones: solo `resolved` con `resolved_at` anterior al corte. Una abierta, pendiente o pospuesta nunca se
  borra, por vieja que sea. Borrarla borra sus mensajes, notas, archivos y lecturas (cascada) y encola el borrado de los
  objetos del almacenamiento (0029).
- Archivos: los adjuntos de mensajes creados antes del corte, en cualquier estado de conversación. El mensaje queda y su
  texto también; la marca «Datos ocultos» suma «archivos borrados por la retención» (clase `retention` en
  `messages.redactions`, la misma lista de 0066).
- Etiqueta que conserva: minúsculas, 1 a 32 caracteres, sin espacios al borde. Vacía: ninguna conversación se conserva
  aparte.
- Un mensaje programado pendiente (0083) o el cierre automático (0082) no cambian: la retención mira solo resueltas.

## 6. Concurrencia e idempotencia
- Guardar usa `version` (409 `version_conflict` con una vieja).
- Cada tanda borra con `FOR UPDATE SKIP LOCKED`: una conversación que alguien cambia en ese momento queda para el día
  siguiente.
- Repetir el pase es seguro: lo ya borrado no se cuenta otra vez y la marca `retention` se agrega una sola vez.
- El job es global (`SystemJob`), `MaxAttempts 1`, corre cada 24 h y una vez al arrancar el líder.

## 7. Contratos
- `GET /api/v1/privacy/retention` → `Retention` (apagada si nunca se guardó, `version 0`).
- `PUT /api/v1/privacy/retention` con `RetentionInput {conversations_days, files_days, keep_tag, version}` →
  `Retention`; `422 out_of_range`, `422 invalid_tag`, `409 version_conflict`, `403`.
- `POST /api/v1/privacy/retention/preview` con `RetentionInput` → `{conversations, files}`; no cambia nada.

## 8. Datos
- Tabla `retention_settings` (una fila por empresa, RLS): días nulos o dentro de rango (CHECK), `keep_tag`, `version`,
  `updated_by`, `last_run_at`, `last_conversations`, `last_files`.
- Índice `conversations_resolved_at (tenant_id, resolved_at) WHERE status = 'resolved'` para el corte.

## 9. UX
- Sección «Retención» al final de Datos sensibles, con dos casillas, días, etiqueta, «Ver cuánto se borraría» y
  Guardar. El diálogo de confirmación dice que lo borrado no se recupera.
- La marca de un mensaje dice «archivos borrados por la retención».

## 10. Observabilidad y auditoría
- `privacy.retention_changed` con los días y la etiqueta anteriores y nuevos.
- `privacy.retention_ran` (actor Sistema) con cuántas conversaciones y mensajes con archivos borró.
- Ningún log lleva contenido de mensajes.

## 11. Tests
- Dominio: rangos, etiqueta, `On`.
- Integración `TestRetention_DeletesWhatIsOlder`: resuelta vieja borrada, resuelta nueva y abierta vieja quedan, la
  etiqueta conserva, los archivos viejos se borran y el mensaje queda marcado, la vista previa cuenta sin borrar.
- Aislamiento: las tres operaciones por tenant y el job de sistema.
- Web: contar, confirmar y guardar; días fuera de rango desactivan Guardar.

## 12. Criterios de aceptación
- Apagada, el pase no borra nada. Encendida, borra solo lo que cumple §5 y lo registra.
- Un administrador ve el conteo antes de guardar y confirma si borra más.

## 13. Rollout
Sin bandera: apagada por defecto en todas las empresas. La migración solo agrega tabla e índice.

## 14. Clarificaciones
- ¿Por bandeja? Una por empresa: es la política de la empresa y una sola regla es más fácil de auditar. Por bandeja
  puede sumarse después sin cambiar la tabla de corte.
- ¿Mínimos? 30 días para conversaciones y 7 para archivos, para que un error al escribir no borre lo de esta semana.

## 15. Preguntas abiertas
Ninguna. Diego pidió decidir con la mejor opción (2027-01-02); las decisiones están en §14.

## 16. Notas de implementación
- Los archivos van antes que las conversaciones, para que una conversación que se borra no se cuente dos veces.
- El tope diario (20 × 500) evita un pase eterno la primera vez; el resto sigue al día siguiente.
