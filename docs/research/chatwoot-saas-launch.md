# Chatwoot: licencia, copias y avisos de la instalación

Referencia para la spec [0047](../../specs/0047-saas-launch-without-server/spec.md). Solo comportamiento, sin copiar código. Versión estudiada: **v4.21.0**. No se leyó `enterprise/`.

## 1. Licencia
- `LICENSE` en la raíz: todo lo que está fuera de `enterprise/` es MIT; `enterprise/` tiene su propia licencia comercial (open core).
- Consecuencia: cualquiera puede tomar el núcleo, cerrarlo y ofrecerlo como servicio. Chatwoot se protege con las funciones de pago, no con la licencia.

## 2. Copias de seguridad
- No hay copias integradas. `cwctl --upgrade` recuerda hacer una antes de actualizar, pero no la hace (ver [chatwoot-self-hosting](chatwoot-self-hosting.md) §6).
- No hay restauración a un punto en el tiempo: quien la quiere monta WAL-G, pgBackRest o una base gestionada por su cuenta.
- Los adjuntos (ActiveStorage) quedan fuera de cualquier copia que no se haga a mano.

## 3. Salud y avisos
- Super Admin tiene una página «Instance health» (`app/controllers/super_admin/instance_statuses_controller.rb`): versión, SHA, si Postgres responde, si Redis responde y su memoria, migraciones pendientes y si la clave secreta sigue siendo la de ejemplo.
- Es una foto al abrir la página: nada avisa cuando algo falla. Sidekiq tiene su propio panel, sin avisos.
- Las métricas salen solo hacia APMs de terceros (New Relic, Datadog, Elastic, Scout) configurados por variables.

## 4. Lo que omni hace distinto
| Tema | Chatwoot | omni (spec 0047) |
|---|---|---|
| Licencia | MIT + enterprise cerrado | AGPL-3.0 para servidor y panel, MIT para el widget que se pega en webs (ADR-0027) |
| Copias | ninguna | copia diaria lógica (ya existe) + copia base y archivo continuo del WAL para volver a cualquier minuto; copia fuera del servidor opcional |
| Adjuntos | a mano | se copian con la misma orden a un bucket externo |
| Salud | foto en Super Admin | `omni ops status` y avisos por correo al operador cuando algo cambia (trabajos fallidos, cola atascada, archivo del WAL, copia vieja) |
