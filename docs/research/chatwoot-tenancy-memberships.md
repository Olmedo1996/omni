# Investigación: cuentas, pertenencias, roles e invitaciones en Chatwoot

- **Referencia**: Chatwoot `v4.20.3` (copia local de solo lectura). Las referencias `ruta:línea` son de ese tag.
- **Fecha de consulta**: 2026-12-07.
- **Para**: spec 0004 `tenancy-memberships`.
- **Alcance**: solo comportamiento. No se ha leído `enterprise/`, así que los roles personalizados, el borrado de cuenta iniciado por un admin y las restricciones por plan se describen desde fuera: esquema, puntos de extensión y documentación pública.
- **Convención**: **[H]** = hecho verificado con referencia; **[S]** = suposición o inferencia.

---

## 1. Modelo de datos (`db/schema.rb`)

**accounts** (`db/schema.rb:66-82`, `app/models/account.rb`)
- [H] El id es un `serial` entero secuencial. Hay `name` (obligatorio), `locale` (enum entero, por defecto `en`), `domain` (≤100, el dominio de correo entrante que se usa para construir direcciones de respuesta, `account.rb:45-48`), `support_email` (≤100) y `feature_flags`/`feature_flags_ext_1` (bitsets).
- [H] También hay `auto_resolve_duration` (entero heredado), `limits` (jsonb), `custom_attributes` (jsonb: onboarding, industria, tamaño, `timezone`…), `status` (enum `active`/`suspended`, con índice), `internal_attributes` (jsonb, guarda el historial de suspensiones) y `settings` (jsonb validado con JSON Schema).
- [H] Dentro de `settings` se guardan los ajustes de auto-resolución (`auto_resolve_after`, `auto_resolve_message`, `auto_resolve_ignore_waiting`, `auto_resolve_label`), `reporting_timezone`, `enforce_mfa`, traducción, etc. (`account.rb:57-63`).
- [H] Validaciones (`account.rb:44-55`): el nombre es obligatorio, `auto_resolve_after` tiene un mínimo configurable, `reporting_timezone` debe ser una zona válida y `support_email` debe ser una dirección válida.
- [H] Si `support_email` está vacío se usa el remitente global de la instalación (`account.rb:160-162`). Con `domain` pasa lo mismo: se recurre a la variable global (`account.rb:155-158`).
- [H] Al insertar una cuenta, unos triggers crean secuencias por cuenta para el `display_id` de conversaciones y campañas (`schema.rb:1910-1937`). Al destruir la cuenta se borran (`account.rb:242-245`).

**account_users**: la pertenencia (`db/schema.rb:45-64`, `app/models/account_user.rb`)
- [H] Columnas: `account_id` y `user_id` (ambas **nullable** y **sin FK**: no aparecen en la lista de `add_foreign_key`, `schema.rb:1890-1909`), `role` (entero, 0=agent y 1=administrator, `account_user.rb:36`), `inviter_id`, `custom_role_id`, `agent_capacity_policy_id`, `active_at`, `availability` (online/offline/busy), `auto_offline`, `accepts_conversations` y `accepts_calls`.
- [H] Hay un índice **único** `(account_id, user_id)` y además una validación de unicidad en el modelo (`account_user.rb:48`).
- [H] La disponibilidad (presencia) se guarda **por cuenta** en esta tabla. Sigue existiendo una columna heredada `users.availability` marcada como TODO para eliminar (`user.rb:70-72`).

**users** (`db/schema.rb:1820-1859`)
- [H] Los usuarios son **globales a la instalación**: no tienen `account_id`. Un usuario pertenece a N cuentas a través de `account_users` (`user.rb:87-88`).
- [H] Para invitaciones y tenancy importan estas columnas: `email` (con índice **no único**), `uid`+`provider` (índice único; `uid` se iguala al email al crear el usuario, `user.rb:160-162`), `confirmation_token`, `confirmed_at`, `confirmation_sent_at`, `unconfirmed_email`, `reset_password_token` (único), `reset_password_sent_at`, `tokens` (sesiones devise_token_auth), `pubsub_token` y `type`.
- [H] `type` hace herencia de tabla única: un `SuperAdmin` es un `User` con `type='SuperAdmin'` (`app/models/super_admin.rb:47`).
- [H] El email se normaliza a minúsculas antes de validar (`user.rb:126-128`).

**custom_roles** (`db/schema.rb:1233-1241`)
- [H] Columnas: `name`, `description`, `account_id` (no nulo) y `permissions` (array de texto). No tiene índice único por nombre dentro de la cuenta ni FK.
- [H] `account_users.custom_role_id` apunta a esta tabla, también sin FK.
- [H] Según la documentación pública hay 6 permisos combinables. Tres son de conversaciones (todas / no asignadas y propias / en las que participa) y los otros son contactos, informes y base de conocimiento. Fuente: <https://www.chatwoot.com/hc/user-guide/articles/1741923706-manage-team-access-control-with-flexible-role_based-permissions> (consultada el 2026-12-07).
- [H] En OSS, los permisos efectivos de una pertenencia son solo `administrator` o `agent` (`account_user.rb:62-64`). Enterprise los amplía con un `prepend` (`account_user.rb:116`).

**Otras tablas**
- [H] **access_tokens** (`schema.rb:21-29`): son polimórficas (owner = User, AgentBot o PlatformApp), con `token` único guardado tal cual. La búsqueda es directa por el valor recibido (`app/controllers/concerns/access_token_auth_helper.rb:13-16`).
- [H] **user_sessions** (`schema.rb:1800-1818`) registra dispositivos y sesiones por usuario.

## 2. Flujos

**2.1 Registro y creación de cuenta (SaaS)**
- [H] Entrada: `POST /api/v1/accounts`, sin autenticación (`app/controllers/api/v1/accounts_controller.rb:5-10`). Antes de crear nada exige que el registro esté habilitado globalmente (si no, responde 404, `:156-160`), que lleguen nombre de cuenta o nombre de usuario (`:100-109`) y un captcha válido (`:176-178`).
- [H] El builder de cuentas (`app/builders/account_builder.rb:7-20`) primero valida el dominio del email y que el email no exista. Si ya existe, lanza un error de "usuario ya existe" (`:38-44`), lo que permite enumerar emails.
- [H] Después, en **una sola transacción**, crea la cuenta con `onboarding_step='account_details'` (`:46-53`), crea el usuario (`:77-85`) y crea la pertenencia con rol **administrator** (`:64-70`).
- [H] El locale de la cuenta se toma del locale de la petición, no del parámetro `locale` que recibe el builder (`:49`).
- [H] Si quien registra no está autenticado, la respuesta solo devuelve el email. No se crea sesión hasta que confirma su correo (`accounts_controller.rb:37-44`).
- [H] Si quien registra ya está autenticado ("añadir cuenta" desde el dashboard), se crea otra cuenta y él queda como administrador. En desarrollo esto depende de la config `CREATE_NEW_ACCOUNT_FROM_DASHBOARD` (`db/seeds.rb:14-18`).

**2.2 Alta del primer administrador en self-hosted (installation onboarding)**
- [H] En producción, el seed deja una bandera en Redis (`db/seeds.rb:6-9`). Mientras exista, `GET/POST /installation/onboarding` está disponible **sin autenticación** (`config/routes.rb:870-873`, `app/controllers/installation/onboarding_controller.rb:40-42`).
- [H] El POST usa el mismo builder con `super_admin: true` y `confirmed: true`. El resultado es una cuenta, un usuario `SuperAdmin` ya confirmado y su pertenencia como administrador. Después borra la bandera y, si se pidió, registra la instancia en el hub de Chatwoot (`:6-38`).

**2.3 Invitar a un agente**
- [H] Ruta: `POST /api/v1/accounts/:account_id/agents`. Solo pueden usarla administradores (`app/policies/user_policy.rb:6-8`).
- [H] El builder de agentes (`app/builders/agent_builder.rb:24-36`):
  - Toma un **lock de fila sobre la cuenta** (`SELECT … FOR UPDATE`) para comprobar el límite de asientos (`:25-26`, `:40-42`).
  - Busca el usuario por email. Si no existe, lo crea con una contraseña aleatoria temporal y sin enviar la confirmación automática (`:46-58`).
  - Crea la pertenencia con `inviter_id`, rol (por defecto agent) y disponibilidad (por defecto offline) (`:73-83`).
  - Si el usuario es nuevo, reserva capacidad de envío de emails de la cuenta (`:66-70`).
  - El email de confirmación se envía **fuera del lock**, al final (`:34`).
- [H] **Si el usuario ya existía, no se envía ningún correo** en la ruta OSS: el envío depende de que el usuario sea nuevo (`agent_builder.rb:62-64`). El usuario aparece en la nueva cuenta sin tener que aceptar nada.
- [H] Alta masiva en el onboarding: `POST …/agents/bulk_create`. Pone el lock sobre la cuenta, comprueba el número total de asientos disponibles e **ignora en silencio** los emails inválidos, que solo se registran en el log (`agents_controller.rb:36-46, 78-104`).

**2.4 Aceptar la invitación**
- [H] El correo de confirmación es una plantilla que, para usuarios invitados (con `inviter` y sin cambio de email pendiente), cambia el enlace. En lugar del token de confirmación usa un **token de restablecimiento de contraseña** generado al renderizar el mail (`app/views/devise/mailer/confirmation_instructions.html.erb:37-53`).
- [H] La cuenta que muestra el mail es la de la **primera** pertenencia del usuario (`:4-6`).
- [H] Al fijar la contraseña (`app/controllers/devise_overrides/passwords_controller.rb:20-34`) el token se compara contra su digest. Si el usuario no está confirmado y tiene alguna pertenencia con `inviter_id`, el token es válido **7 días** (`:5, :38-46`). En los demás casos vale 6 horas (`config/initializers/devise.rb:203`).
- [H] Al aceptar se guarda la contraseña, se anulan los tokens de reset y confirmación, se **invalidan todas las sesiones** (`tokens = {}`), se confirma al usuario y se abre una sesión nueva (`:48-57`, `:28-30`).
- [H] Por el otro camino, el de confirmación (`devise_overrides/confirmations_controller.rb:7-12`), el token se busca **tal cual se recibe** y no caduca: `confirm_within` está comentado (`devise.rb:124-130`).
- [H] Reenvío:
  - Endpoint público con captcha y rate limit (`config/routes.rb:11`, `app/controllers/auth/resend_confirmations_controller.rb:15-24`). Siempre responde 200, así que no permite enumerar.
  - Desde el panel de super admin (`super_admin/users_controller.rb:58-68`).
  - [S] No hemos visto un botón "reenviar invitación" en la lista de agentes de la cuenta (`settings/agents/Index.vue` solo ofrece editar y borrar).
- [H] Cada envío **regenera** el token de reset. El enlace anterior deja de funcionar porque solo existe una columna `reset_password_token` por usuario.

**2.5 Cuenta activa y cambio de cuenta**
- [H] La cuenta de cada petición la decide **`:account_id` en la URL** (`/api/v1/accounts/:account_id/...`). El controlador base (`api/v1/accounts/base_controller.rb:1-8`) resuelve la cuenta (`ensure_current_account_helper.rb:9-21`) en este orden:
  1. Busca la cuenta por id; si no existe, responde 404.
  2. Si está suspendida, responde 401 "suspendida".
  3. Busca la pertenencia del usuario en esa cuenta; si no hay, responde 401.
  4. Deja `Current.account` y `Current.account_user` para el resto de la petición.
- [H] Cuando la petición la hace un bot, basta con que el bot sea de esa cuenta o esté conectado a un inbox suyo (`:29-34`).
- [H] Se valida en **cada petición**. No existe un claim de "cuenta activa" en la sesión.
- [H] La "cuenta por defecto" al iniciar sesión es la pertenencia con el `active_at` más reciente (`app/views/api/v1/models/_user.json.jbuilder:5, 9`). El perfil devuelve la lista de cuentas con rol, permisos, estado y disponibilidad (`:32-55`).
- [H] El frontend marca la cuenta como activa con `POST /accounts/:id/update_active_at` (`accounts_controller.rb:63-67`).
- [H] WebSocket: el canal valida que la cuenta pedida esté entre las del usuario (`app/channels/room_channel.rb:64-71`). Se suscribe a un stream por pertenencia y, cuando llega el evento de baja, **cierra la conexión** (`:38-44`, `account_user.rb:85-87`).
- [H] El token de API personal (`api_access_token`) es **uno por usuario y vale para todas sus cuentas**. La cuenta la sigue marcando la URL.

**2.6 Ajustes generales de la cuenta**
- [H] `PATCH /api/v1/accounts/:id` (`accounts_controller.rb:55-61`), solo para administradores (`account_policy.rb:14-16`). Acepta:
  - `name`, `locale`, `domain` y `support_email`.
  - Atributos de onboarding/perfil: `industry`, `company_size`, `timezone`, `referral_source`, `user_role` y `website`. Se guardan en `custom_attributes` y `timezone` **no se valida** (`:141-143`).
  - Los ajustes de auto-resolución, transcripción y traducción, más `enforce_mfa` si la MFA está habilitada en la instalación (`:149-154`).
- [H] Los JSONB se actualizan con **merge en memoria y guardado completo**, sin control de versión (`:57-60`).
- [H] La documentación pública confirma que la página es solo para administradores y que muestra el ID de cuenta y la versión: <https://www.chatwoot.com/hc/user-guide/articles/1677480617-customizing-your-general-settings> (2026-12-07).

**2.7 Quitar a un miembro**
- [H] `DELETE …/agents/:id` (solo administradores) destruye la pertenencia (`agents_controller.rb:30-34`).
- [H] Al destruirla, un callback `after_destroy` (no `after_commit`) encola un job en la cola `low` (`account_user.rb:42, 58-60`). Ese job hace, en una transacción (`app/jobs/agents/destroy_job.rb:4-40`):
  - borra la configuración de notificaciones de esa cuenta;
  - saca al usuario de los equipos y los inboxes de la cuenta;
  - **desasigna sus conversaciones** (`assignee_id = NULL`, en lote y sin callbacks, `:32-40`), que quedan abiertas y sin asignar.
- [H] Si el usuario se queda **sin ninguna pertenencia**, se borra el propio `User` en segundo plano (`agents_controller.rb:115-117`). Eso **anula el autor (sender) de todos sus mensajes** (`user.rb:101`) y de sus notas y artículos (`user.rb:108, 114`).
- [H] Super admin y Platform API también pueden borrar pertenencias (`super_admin/account_users_controller.rb:20-27`, `platform/api/v1/account_users_controller.rb:15-18`).

**2.8 Cambio de rol**
- [H] `PATCH …/agents/:id` acepta `role`, `availability` y `auto_offline` sobre la pertenencia (`agents_controller.rb:25-28, 58-60`). Solo pueden hacerlo administradores (`user_policy.rb:10-12`).
- [H] El backend no impide que un admin se cambie el rol a sí mismo: la búsqueda incluye al usuario actual (`:54-56`).
- [H] Platform API: hace un upsert de la pertenencia con cualquier rol (`platform/api/v1/account_users_controller.rb:9-13`).

**2.9 Suspensión y borrado**
- [H] Solo el super admin suspende o reactiva (`super_admin/accounts_controller.rb:50-53, 83-127`). Una suspensión exige categoría (spam, falta de pago u otra; `account.rb:40`) y motivo de ≤256 caracteres. Se guarda un historial con quién y cuándo en `internal_attributes`.
- [H] Efecto de la suspensión: la API con ámbito de cuenta devuelve 401 (`ensure_current_account_helper.rb:11`).
- [H] Borrado desde super admin: inmediato, encola un job que destruye la cuenta (`super_admin/accounts_controller.rb:72-79`). Ese job purga en lotes de 5000 las asociaciones pesadas antes de destruir (`app/jobs/delete_object_job.rb:6-40`). El resto cae en `destroy_async` (`account.rb:66-111`).
- [H] Borrado programado: un job periódico busca cuentas con `custom_attributes.marked_for_deletion_at` vencido (`app/jobs/internal/delete_accounts_job.rb:16-26`). Para cada una, el servicio (`app/services/account_deletion_service.rb:11-51`):
  - anonimiza el email de los usuarios que solo pertenecían a esa cuenta;
  - envía un correo de cumplimiento;
  - encola el borrado.
- [S] El marcado (`toggle_deletion`, permitido a administradores en `account_policy.rb:34-36`) vive en un módulo enterprise que no hemos leído. La ayuda pública dice que solo existe en Cloud, que pide escribir el nombre de la cuenta, que hay un periodo de gracia cancelable y un banner, y que también puede dispararse por inactividad (URL de §2.6).

**2.10 Super admin y Platform**
- [H] El super admin es un `User` de tipo `SuperAdmin` con un panel aparte (`config/routes.rb:828-863`). Desde ahí gestiona cuentas, usuarios y pertenencias y puede **suplantar** usuarios, lo que queda registrado en un log de suplantación (`super_admin/users_controller.rb:70-81`).
- [H] Platform API: apps con token propio que solo pueden tocar los recursos que tienen registrados como permitidos (`platform_controller.rb:28-32`). Desde ahí pueden crear cuentas, usuarios y pertenencias.

## 3. Autorización (quién puede qué)

| Acción | Administrador | Agente | Rol personalizado [S] | Super admin |
|---|---|---|---|---|
| Ver la cuenta y su configuración básica | Sí | Sí (`account_policy.rb:2-4`) | Sí | Por el panel |
| Editar los ajustes de la cuenta | Sí (`:14-16`) | No | No (según la ayuda pública) | Sí, por el panel |
| Listar miembros | Sí | Sí (`user_policy.rb:2-4`) | Sí | Sí |
| Invitar, editar o quitar miembros y cambiar roles | Sí (`user_policy.rb:6-20`) | No | No | Sí |
| Facturación y marcar borrado | Sí (`account_policy.rb:22-47`) | No | No | Borrado inmediato |
| Suspender o reactivar | No | No | No | Sí |

- [H] Pundit recibe usuario, cuenta y pertenencia (`accounts_controller.rb:180-186`, `app/policies/application_policy.rb:4-10`). Todo se decide con el rol de la pertenencia y no hay permisos a nivel de usuario.
- [S] En enterprise, un rol personalizado mantiene `role=agent` y añade permisos finos por encima. No puede administrar miembros.

## 4. Puntos débiles (con evidencia)

1. **El "último administrador" solo se protege en el frontend.**
   - [H] La UI oculta "editar" para uno mismo y "borrar" para el último admin confirmado (`app/javascript/dashboard/routes/dashboard/settings/agents/Index.vue:87-104`).
   - [H] El backend no comprueba nada (`agents_controller.rb:25-34`). Por API, un admin puede degradarse o borrarse aunque sea el único.
   - [H] Si dos admins se degradan a la vez, la cuenta se queda con cero administradores: no hay ninguna constraint ni lock.
2. **La baja puede borrar al usuario global.**
   - [H] Si es su última pertenencia, se borra el `User` (`agents_controller.rb:115-117`). Eso incluye a un super admin (issue #16354) y anula la autoría de sus mensajes (`user.rb:101`).
3. **La limpieza de la baja es asíncrona e incompleta.**
   - [H] El job se encola desde `after_destroy`, dentro de la transacción (`account_user.rb:42`), y corre en la cola `low`. Durante esa ventana el usuario sigue como asignado.
   - [H] No borra a los participantes de conversación (#16116). Deja `inviter_id` colgando (#16687): no hay FK y la asociación `invitees` se declara en la dirección equivocada (`user.rb:102`).
4. **Integridad delegada en el modelo.**
   - [H] `account_users`, `custom_roles` y `access_tokens` no tienen FK (`schema.rb:1890-1909`). `account_users.account_id` y `user_id` admiten NULL. `users.email` no tiene índice único: la unicidad real recae en `(uid, provider)`.
5. **Invitaciones.**
   - [H] Usan el mecanismo de reset de contraseña, con validez de 7 días (`passwords_controller.rb:5`). Hay un único token por usuario y cada reenvío invalida el anterior.
   - [H] El token de confirmación no caduca y se guarda en claro (`confirmations_controller.rb:8`, `devise.rb:130`).
   - [H] No existe una entidad "invitación": una invitación pendiente es un `User` no confirmado más una pertenencia con `inviter_id` (`passwords_controller.rb:44-46`). No se puede revocar una invitación sin borrar la pertenencia.
   - [H] Un usuario existente se añade sin aviso ni consentimiento (`agent_builder.rb:62-64`). El mail nombra la primera cuenta del usuario y no necesariamente la que invita (`confirmation_instructions.html.erb:4-6`).
6. **`account_id` en la URL.**
   - [H] Primero se busca la cuenta y después la pertenencia (`ensure_current_account_helper.rb:10-14`). Las respuestas distinguen "no existe" (404), "suspendida" (401) y "no autorizado" (401). Con ids secuenciales (`serial`) esto permite enumerar cuentas y saber cuáles están suspendidas.
7. **Super admin creado por el primero que llega.**
   - [H] `/installation/onboarding` es público mientras exista la bandera de Redis. La bandera se borra después de crear al usuario y la operación no es atómica (`onboarding_controller.rb:6-21, 29-31`). Dos POST concurrentes podrían crear dos super admins.
   - [S] En instalaciones expuestas, cualquiera que llegue antes que el operador se queda la instancia.
8. **Ajustes sin concurrencia optimista.** [H] Los merges de JSONB se hacen en memoria y la última escritura gana (`accounts_controller.rb:57-60`).
9. **Sesiones con rol obsoleto.** [H] Cuando cambia el rol, las pestañas abiertas siguen mostrando el rol antiguo hasta recargar (#15549). La autorización del servidor sí usa el rol vigente.
10. **Tokens.** [H] El token de API es por usuario, no por pertenencia, y no tiene alcance limitado. Se busca en claro (`access_token_auth_helper.rb:15`). Hay una petición abierta de claves con alcance (#12590).

## 5. Quejas de usuarios (GitHub, verificadas vía API el 2026-12-07)

- Invitaciones que no llegan:
  - #11703 Can't receive invitation email: <https://github.com/chatwoot/chatwoot/issues/11703>
  - #9517 Email invitation wont send email & unable to reset user password: <https://github.com/chatwoot/chatwoot/issues/9517>
  - #9130 Agent is getting double invitation mail: <https://github.com/chatwoot/chatwoot/issues/9130>
- Quitar agentes:
  - #5224 Remove assignment if agent is removed from the account: <https://github.com/chatwoot/chatwoot/issues/5224>
  - #16116 participante obsoleto tras la baja: <https://github.com/chatwoot/chatwoot/issues/16116>
  - #16687 `inviter_id` colgando: <https://github.com/chatwoot/chatwoot/issues/16687>
  - #16354 borrar a un Super Admin desde Agentes borra su usuario: <https://github.com/chatwoot/chatwoot/issues/16354>
  - #5457 mensajes "unassigned by admin" al borrar un agente: <https://github.com/chatwoot/chatwoot/issues/5457>
  - #5747 un agente borrado no puede volver a añadirse con el mismo email: <https://github.com/chatwoot/chatwoot/issues/5747>
  - #5502 la presencia sigue mostrando a agentes retirados: <https://github.com/chatwoot/chatwoot/issues/5502>
  - #1758 petición de *suspender* a un agente en vez de borrarlo: <https://github.com/chatwoot/chatwoot/issues/1758>
- Roles:
  - #15549 rol obsoleto en sesiones abiertas: <https://github.com/chatwoot/chatwoot/issues/15549>
  - #16107 la lista de inboxes no se refresca tras cambiar el rol: <https://github.com/chatwoot/chatwoot/issues/16107>
  - #11880 administradores que pierden las opciones de admin (cerrada como not_planned): <https://github.com/chatwoot/chatwoot/issues/11880>
  - #4216 roles y permisos personalizados en CE: <https://github.com/chatwoot/chatwoot/issues/4216>
  - #14095 impedir que agentes reasignen (CE): <https://github.com/chatwoot/chatwoot/issues/14095>
- Multi-cuenta:
  - #14073 indicador de no leídos por cuenta en el selector de workspace: <https://github.com/chatwoot/chatwoot/issues/14073>
  - #13412 vista única para todas las cuentas: <https://github.com/chatwoot/chatwoot/issues/13412>
  - #10802 informes que mezclan cuentas: <https://github.com/chatwoot/chatwoot/issues/10802>
  - #12602 el mismo bot en varias cuentas: <https://github.com/chatwoot/chatwoot/issues/12602>
- Cuenta:
  - #6316 la pertenencia no se borra al borrar la cuenta: <https://github.com/chatwoot/chatwoot/issues/6316>
  - #5505 cuenta suspendida tras actualizar la versión: <https://github.com/chatwoot/chatwoot/issues/5505>
  - #15857 el borrado masivo de cuentas o inboxes deja sin procesar los webhooks entrantes: <https://github.com/chatwoot/chatwoot/issues/15857>
- No encontramos ningún issue con el texto "last administrator" (búsqueda con 0 resultados). [S] El hueco de §4.1 parece no estar reportado.

## 6. Lecciones para omni (hechos y opciones, sin decidir)

- **Último administrador.** Opciones:
  - (a) comprobarlo en la misma transacción con `SELECT … FOR UPDATE` sobre las pertenencias admin de la cuenta;
  - (b) un trigger o constraint diferida que exija ≥1 admin;
  - (c) un rol "owner" único por cuenta, protegido por un índice único parcial.

  CLAUDE.md exige que lo garantice PostgreSQL, así que la protección solo en UI queda descartada.
- **Entidad invitación propia.** Opciones: una tabla con estado (pending/accepted/revoked/expired), `expires_at`, token aleatorio guardado como hash y un índice único parcial `(tenant_id, email) WHERE status='pending'`. Así se puede revocar o reenviar sin tocar al usuario. Queda por decidir si un usuario existente debe **aceptar** antes de entrar en la cuenta, cosa que Chatwoot no pide.
- **Baja de miembro.** Opciones: soft-delete de la pertenencia (`removed_at`) en vez de borrar el usuario; no borrar nunca el `User` global por una baja, para conservar la autoría; reasignar o desasignar las conversaciones en la **misma transacción** o con un job River `InsertTx` idempotente; limpiar participantes, equipos e inboxes; cerrar los websockets.
- **Integridad.** FK reales con `ON DELETE` explícito en `memberships`, `custom_roles` e `invitations`; `NOT NULL` en `tenant_id`/`user_id`; unicidad de email global con `citext` o `lower()`.
- **Resolución del tenant.** Chatwoot lo toma de la URL y valida la pertenencia en cada petición. Opciones para omni: URL igual, pero con 404 uniforme para "no existe", "no eres miembro" y "suspendida"; ids no secuenciales en la URL; o tenant fijado en la sesión o token (encaja con "el tenant sale de la sesión validada").
- **Onboarding de instalación.** Opciones: token de un solo uso impreso en el log o la CLI al arrancar, o comando CLI para crear el primer admin. Cualquiera de las dos con un "claim" atómico en BD (fila única), no una bandera en Redis.
- **Ajustes.** Columnas tipadas o JSONB validado con `version` para concurrencia optimista; validar la zona horaria (Chatwoot no lo hace con `custom_attributes.timezone`).
- **Roles.** El modelo base admin/agent + roles personalizados con permisos en un array es sencillo. Queda decidir si los permisos van en un catálogo cerrado (enum) y cómo se propaga un cambio de rol a las sesiones abiertas (evento de invalidación).
- **Suspensión y borrado.** Suspensión con motivo e historial auditable. Borrado en dos fases (marcar con periodo de gracia y purgar en lotes en una cola que no deje sin procesar el tráfico en vivo, #15857).
- **Tokens de API.** Por pertenencia (tenant) o con alcance limitado, guardados como hash.

## Preguntas abiertas
1. ¿Un usuario puede pertenecer a varios tenants en el MVP, o empezamos con uno solo?
2. ¿Hace falta aceptación explícita cuando invitamos a un usuario que ya existe?
3. ¿Qué pasa con las conversaciones abiertas de un miembro retirado: quedan sin asignar, se reasignan o las elige el admin?
4. ¿Habrá un rol "owner" distinto de administrador?
5. ¿El super admin de plataforma es otra entidad (no un tipo de usuario) y está en otro dominio de autenticación?
6. ¿Se puede salir voluntariamente de un tenant?
7. ¿Qué bloquea exactamente la suspensión: API, websockets, webhooks entrantes, envíos salientes? Chatwoot solo corta la API con ámbito de cuenta [H]; del resto no lo hemos verificado.

## Criterios de aceptación propuestos (borrador para la spec)
- No se puede dejar un tenant sin administradores activos, ni en concurrencia (test con dos degradaciones en paralelo).
- Una invitación caduca, se puede revocar y se puede reenviar. El token se guarda como hash y aceptarla es idempotente.
- Una petición a un tenant al que el usuario no pertenece devuelve la misma respuesta que la de un tenant inexistente.
- Retirar a un miembro no borra al usuario global ni la autoría de sus mensajes, y sus conversaciones quedan en un estado definido en la misma transacción o en un job idempotente.
- Toda escritura sobre pertenencias, invitaciones y ajustes queda auditada (quién y cuándo).
