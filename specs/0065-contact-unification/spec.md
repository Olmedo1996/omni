# 0065 · Unificación automática de contactos

**Estado:** Approved · **Módulo dueño:** contacts (con webchat, channels y tenancy) · **Fecha:** 2026-12-28

## 1. Problema
Una misma persona termina en dos contactos de omni sin que nadie lo vea:

- Escribe por WhatsApp desde `+5491155550301` y el equipo la había cargado a mano como `+54 11 15 5555 0301`. Son el mismo móvil, pero omni compara el texto y crea otro contacto.
- Entra al sitio de la empresa con su cuenta, el widget la identifica con su teléfono y ese teléfono ya es de su contacto de WhatsApp. omni deja el teléfono fuera para no pegar a nadie a un historial ajeno (spec 0028 §5), pero no avisa a nadie.
- La IA («Guardar datos del contacto», spec 0064) o el formulario del widget dan un correo que ya tiene otro contacto: se salta en silencio.

La unión a mano de la spec 0037 resuelve el caso cuando alguien choca con el dato, pero los duplicados que nadie ve quedan para siempre. Es el punto 12 del plan 07 ([ideas después del MVP](../../docs/plan/07_IDEAS_DESPUES_DEL_MVP.md)): «unión automática segura por teléfono o correo verificado». Chatwoot une solo y sin preguntar, también por lo que escribe un visitante ([investigación](../../docs/research/chatwoot-contact-unification.md)).

## 2. Objetivos / No objetivos
**Objetivos**
- Reconocer como el mismo teléfono las formas que WhatsApp y las personas usan para un mismo móvil en Brasil, México y la Argentina.
- Guardar qué teléfono y qué correo de un contacto están **probados** por un canal, y no solo escritos.
- Una lista de **Posibles duplicados** con los pares que comparten un teléfono o un correo, para unir con la vista previa de la spec 0037 o marcar «No son la misma persona».
- **Unir solo**, si el admin lo enciende, cuando los dos contactos tienen ese teléfono o correo probado. Reversible 7 días y auditado como cualquier unión.
- En la ficha del contacto, sus conversaciones separadas por canal.

**No objetivos (esta spec)**
- Nunca une por nombre, ni por un parecido (decisión D7 del plan). Tampoco sugiere por nombre.
- Probar un correo con DKIM o SPF del mensaje que llega: el canal de correo no comprueba esas firmas todavía, así que su remitente no cuenta como probado.
- Variantes de otros países: solo Brasil, México y la Argentina tienen formas dobles conocidas de un mismo móvil.
- Unir varios contactos a la vez desde la lista.

## 3. Actores, tenant y permisos
- **Admin** (`tenant.update`, el permiso de los ajustes de la empresa): enciende o apaga **Unir solos los contactos con datos probados**.
- **Admin y supervisor** (`contacts.merge`, spec 0037): ven la lista de posibles duplicados, unen y marcan «No son la misma persona».
- **Agentes**: ven en la ficha el aviso «Puede ser la misma persona que…» si tienen `contacts.merge`; los demás no lo ven.
- **omni** (actor del sistema): une solo cuando el ajuste está encendido. La unión queda a su nombre.
- Todo vive por empresa (RLS). Un par de contactos nunca cruza empresas.

## 4. Flujos
### 4.1 Teléfonos equivalentes
1. Cada teléfono guardado tiene su **forma comparable** (§5.1). Dos teléfonos son el mismo si su forma comparable es igual.
2. Un mensaje de WhatsApp de `+5491155550301` encuentra al contacto cargado como `+541115 55550301` y le agrega la identidad, como hoy pasa con el teléfono exacto. Gana siempre la forma exacta si existe.
3. Escribir en la ficha un teléfono equivalente al de otro contacto choca igual que el mismo texto (`409 duplicate_phone`) y muestra el aviso de unir de la spec 0037.

### 4.2 Valores probados
- **Teléfono probado por WhatsApp**: el contacto tiene una identidad de WhatsApp (o del simulador) cuyo número es ese teléfono.
- **Teléfono y correo probados por el sitio**: el widget identifica al visitante con `identifier` y, además, con los datos firmados (`claims_hash`, §7). Hoy la firma cubre solo el `identifier`; el correo y el teléfono que llegan con ella son solo escritos.
- La marca guarda el valor probado y deja de contar si el valor del contacto cambia.

### 4.3 Posibles duplicados
1. omni anota un par cuando:
   - un canal, la IA o el formulario del widget dejan fuera un teléfono o correo porque ya es de otro contacto;
   - el revisor diario encuentra dos contactos con el mismo teléfono comparable (por ejemplo, los que ya existían antes de esta spec);
   - una persona choca con el dato en la ficha y cierra el aviso sin unir.
2. **Contactos → Posibles duplicados** lista los pares abiertos: los dos nombres, el dato que comparten, de dónde salió y cuándo. Cada fila tiene **Revisar y unir** (abre la vista previa de la spec 0037 con los dos) y **No son la misma persona**.
3. La ficha del contacto muestra «Puede ser la misma persona que *Carla Gómez* (mismo teléfono)» con **Revisar**.
4. Un par marcado como «No son la misma persona» no vuelve a sugerirse, aunque se repita el choque.

### 4.4 Unión automática
1. El admin enciende **Ajustes → Contactos → Unir solos los contactos con datos probados** (apagado por defecto).
2. Cuando un par nuevo tiene el mismo dato **probado en los dos contactos** (por ejemplo, el teléfono del WhatsApp de uno y el teléfono firmado por el sitio en el otro), omni lo une solo con las reglas de la spec 0037: queda el contacto más antiguo, sus datos ganan y los vacíos se llenan con los del otro.
3. Los dos historiales dicen «omni unió este contacto con *Carla Gómez*: los dos tenían el teléfono +5491155550301 probado por WhatsApp y por el sitio», con **Deshacer** durante 7 días.
4. Si la unión no se puede hacer sola (los dos tienen una conversación abierta en la misma bandeja, uno está bloqueado, uno está borrado, o los datos chocan en un campo que la unión tendría que elegir), el par queda en **Posibles duplicados** para una persona.

### 4.5 Conversaciones por canal en la ficha
La lista de conversaciones del contacto tiene pestañas **Todas** y una por cada canal en el que escribió (WhatsApp, Correo, Chat web…), con la cantidad. Al unir, se ve de un vistazo qué trajo cada canal.

### Alternativos y de fallo
- **Ajuste apagado**: nada se une solo; los pares van a la lista.
- **Un contacto se borra o se borra del todo**: sus pares se cierran. Si se restaura, el revisor diario puede volver a anotarlos.
- **Una persona une el par a mano antes que omni**: el par queda cerrado como unido; omni no hace nada.
- **Deshacer una unión automática**: los dos contactos vuelven como estaban y el par queda marcado «No son la misma persona», así omni no lo vuelve a unir.
- **Firma de datos inválida**: el widget sigue identificando por el `identifier`; el correo y el teléfono cuentan como escritos.

## 5. Reglas de negocio e invariantes
### 5.1 Forma comparable de un teléfono
Se calcula desde el E.164 que ya guarda omni. Si ninguna regla aplica, es el mismo número.
- **Brasil** (`+55`): un móvil viejo de 8 dígitos que empieza con 6 a 9 gana el 9: `+55 DDD XXXXXXXX` → `+55 DDD 9XXXXXXXX`. Los de 8 dígitos que empiezan con 2 a 5 son fijos y no cambian.
- **México** (`+52`): `+521` + 10 dígitos → `+52` + 10 dígitos.
- **Argentina** (`+54`): el móvil escrito con 15 (`+54` + área + `15` + número, 12 dígitos después del 54) → `+549` + área + número. Si el 15 puede caer en más de un lugar según el largo del área (2, 3 o 4 dígitos), el número queda como está. `+54` sin 9 ni 15 es un fijo y no se toca.
- La forma comparable no reemplaza al teléfono guardado ni se muestra: solo sirve para comparar.

### 5.2 Qué cuenta como probado
- Solo el canal prueba: WhatsApp (el número es la identidad) y el sitio con la firma de datos del widget.
- Ni el agente, ni la IA, ni un formulario, ni una importación prueban un dato.
- El correo que llega por el canal de correo no cuenta como probado (§2).

### 5.3 Pares
- Un par es de dos contactos distintos de la misma empresa, guardado en un orden fijo, así A–B y B–A son el mismo.
- Estados: **abierto**, **descartado** («No son la misma persona») o **unido**. Un par descartado no vuelve a abrirse.
- Al unir dos contactos (a mano o solo), los pares del contacto que desaparece pasan al que queda; si eso repite un par, queda uno solo. El par unido queda **unido**.
- Nunca se anota un par por el nombre.

### 5.4 Unión automática
- Solo con el ajuste encendido y el dato probado en los dos contactos.
- Usa el mismo camino que la unión a mano (spec 0037): misma vista previa, mismos bloqueos, misma copia para deshacer, mismo evento `contact.merged`.
- Queda el contacto más antiguo. En cada campo gana su valor y los vacíos se llenan con el del otro. Si los dos tienen un valor distinto en un campo que no es el dato compartido, la unión no se hace sola.
- Hasta 50 uniones automáticas por empresa por hora: si se pasa, los demás pares quedan abiertos en la lista.

## 6. Concurrencia e idempotencia
- Anotar un par es `INSERT … ON CONFLICT (tenant_id, contact_low, contact_high) DO NOTHING`: el mismo choque repetido deja una fila.
- La unión automática corre en un job por par (clave única: el par), toma los dos contactos con el mismo bloqueo ordenado de la spec 0037 (`lockPair`) y vuelve a leer el estado del par: si ya está unido o descartado, no hace nada.
- Una unión a mano y una automática a la vez: la segunda encuentra el contacto ya unido (`409 contact_merged` en la de la persona, nada en la de omni).
- El revisor diario recorre los teléfonos comparables repetidos por empresa con `SKIP LOCKED` y anota pares; correrlo dos veces no cambia nada.
- La firma de datos se comprueba antes de abrir la transacción; las marcas de probado se escriben en la misma transacción que el dato.

## 7. Contratos
- `GET /contacts/duplicates?cursor=` (`contacts.merge`) → `{items: [{id, contacts: [ContactSummary, ContactSummary], reason: phone|email, value, source: channel|ai|widget|agent|scan, created_at}], next_cursor}`. Solo los abiertos.
- `GET /contacts/{id}/duplicates` (`contacts.merge`) → los pares abiertos de ese contacto, para el aviso de la ficha.
- `POST /contacts/duplicates/{id}/dismiss` (`contacts.merge`) → `204`. Errores: `404`, `409 duplicate_closed`.
- `GET /contacts/settings` (`contacts.read`) y `PUT /contacts/settings` (`tenant.update`) con `{auto_merge: boolean, version}`: ajustes nuevos de contactos.
- `GET /conversations?contact_id=` gana el filtro `channel`, y `GET /contacts/{id}/channels` (`contacts.read`) da `[{kind, count}]` con las conversaciones que el que pide puede ver.
- Widget, identificar: `POST /widget/v1/identify` acepta además `claims_hash`: HMAC-SHA256 con el mismo secreto de `identifier + "\n" + email + "\n" + phone`, en hexadecimal. El SDK suma `claimsHash` a `Omni.identify`. Sin él, todo sigue como hoy.
- El merge de la spec 0037 gana el actor `system` y el motivo `auto` en el historial.
- Límite: `contacts_duplicates_user`, 60 por minuto por persona para listar y descartar.
- Eventos: `contact.merged` como hoy (con `automatic: true`). Ningún evento nuevo para los pares.

## 8. Datos
- `contacts.phone_key text` (forma comparable, la llena la aplicación al escribir el teléfono) con índice `(tenant_id, phone_key)` (no único: los duplicados viejos tienen que poder existir hasta que se unan).
- `contacts.proved_phone text`, `contacts.proved_email text`: el valor que probó un canal; cuenta solo si es igual al valor actual.
- `contacts.proved_by text[]`: qué lo probó (`whatsapp`, `site`), para el texto del historial.
- `contact_duplicates`: `id`, `tenant_id`, `contact_low`, `contact_high` (FK compuestas con `tenant_id`, `ON DELETE CASCADE`), `reason`, `value` (el dato compartido), `source`, `state`, `created_at`, `decided_at`, `decided_by` (NULL si fue omni). Único `(tenant_id, contact_low, contact_high)`, índice parcial de abiertos por empresa y fecha. RLS.
- `contact_settings`: una fila por empresa (`tenant_id` PK, `auto_merge boolean NOT NULL DEFAULT false`, `version`, `updated_by`, `updated_at`); sin fila vale apagado. RLS.
- Migración: llena `phone_key` de los contactos existentes en tandas; el revisor diario anota los pares que eso revela. Una identidad de WhatsApp existente marca el teléfono de su contacto como probado si coinciden.
- Retención: los pares descartados y unidos se borran a los 365 días de su decisión; los abiertos, mientras existan los dos contactos.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot @v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Variantes del teléfono | Brasil y México al buscar contacto; Argentina solo en la identidad (`phone_normalizers/*`) | Brasil, México y el móvil argentino con 15 | La forma con 15 es la que escribe la gente en la Argentina y no se confunde con un fijo |
| Valores verificados | huella por valor desde un JWT (`verifiable_attributes.rb`) | valor probado por WhatsApp o por la firma de datos del widget | Mismo principio; en omni WhatsApp también prueba el teléfono |
| Unión al identificar | siempre sola, también por lo que escribe un visitante sin HMAC (`contact_identify_action.rb:88-97`) | sola solo con el ajuste y el dato probado en los dos | Nadie se pega al historial de otro escribiendo un dato |
| Duplicados sin unir | ocultos | lista para revisar, con «No son la misma persona» | Lo que no es seguro decide una persona |
| Deshacer | no (borra el duplicado) | 7 días, también las automáticas | D7: reversible y auditada |

## 9. UX
- **Contactos**: pestaña **Posibles duplicados** con su cantidad. Estados: cargando, vacío («No hay posibles duplicados. omni avisa acá cuando dos contactos comparten un teléfono o un correo»), error con **Reintentar**. Cada fila: los dos contactos como enlaces, el dato compartido resaltado, el origen y la fecha, **Revisar y unir** y **No son la misma persona** (con confirmación).
- **Ficha del contacto**: aviso arriba con «Puede ser la misma persona que…» y **Revisar**, que abre el panel de unir de la spec 0037 con el otro contacto ya elegido. Después de unir o descartar, el aviso se va.
- **Ajustes → Contactos**: casilla **Unir solos los contactos con datos probados** con la explicación «Solo cuando los dos contactos tienen el mismo teléfono o correo probado por WhatsApp o por tu sitio. Las uniones se pueden deshacer durante 7 días».
- **Historial del contacto**: la unión automática se ve como cualquier unión, con el texto de §4.4 y **Deshacer**.
- **Conversaciones del contacto**: pestañas por canal con su icono y cantidad.
- **Widget → Instalación**: el ejemplo de identificación suma `claimsHash` y cómo calcularlo en el servidor del sitio.
- Atajos: en la lista, flechas para moverse y `Enter` para revisar, como en las demás listas.

## 10. Observabilidad y auditoría
- Métricas: `contacts_duplicates_recorded_total{reason,source}`, `contacts_auto_merged_total`, `contacts_auto_merge_skipped_total{reason}` (open_conversation, blocked, field_conflict, rate).
- Logs sin datos personales: ids de contacto y de par, nunca el teléfono ni el correo.
- Auditoría: `contacts.duplicate_dismissed`, `contacts.auto_merge_changed`, y la unión automática como `contacts.merged` con actor sistema.

## 11. Tests
- **Unitarios**: forma comparable (Brasil móvil y fijo, México 13 y 12 dígitos, Argentina 15 con área de 2, 3 y 4 dígitos, el caso ambiguo, otros países); marca de probado que deja de contar al cambiar el valor; orden del par.
- **Integración**: mensaje de WhatsApp que encuentra al contacto con la forma argentina con 15; choque en la ficha con un teléfono equivalente; widget con firma de datos que choca con el WhatsApp y une solo con el ajuste encendido; lo mismo con el ajuste apagado deja el par en la lista; unión bloqueada por conversación abierta queda en la lista; descartar; deshacer una automática descarta el par; revisor diario sobre duplicados viejos.
- **Concurrencia**: dos choques iguales a la vez dejan un par; unión a mano y automática a la vez dejan una unión.
- **Aislamiento**: los endpoints nuevos, el job de unión y del revisor y la tabla `contact_duplicates` se declaran en `tests/isolation`; un par nunca mezcla empresas.
- **E2E**: dos contactos con el mismo móvil en dos formas aparecen en Posibles duplicados; descartar uno y unir otro desde la lista.

## 12. Criterios de aceptación
- [ ] Dado un contacto cargado como `+54 11 15 5555 0301`, cuando llega un WhatsApp de `+5491155550301`, entonces el mensaje entra en ese contacto.
- [ ] Dado un contacto de WhatsApp con su teléfono, cuando el widget identifica a un visitante con ese teléfono firmado y el ajuste está encendido, entonces los dos contactos quedan unidos y el historial lo dice con **Deshacer**.
- [ ] Dado el mismo caso con el ajuste apagado, entonces el par aparece en **Posibles duplicados** y no se une.
- [ ] Dado un teléfono solo escrito en uno de los dos contactos, entonces nunca se une solo.
- [ ] Dado un par marcado como «No son la misma persona», cuando el mismo dato vuelve a chocar, entonces no vuelve a la lista.
- [ ] Dado un contacto con conversaciones por WhatsApp y por correo, cuando abro su ficha, entonces veo las pestañas Todas, WhatsApp y Correo con sus cantidades.

## 13. Rollout
- Sin feature flag: la lista y las variantes de teléfono funcionan desde el día uno; la unión automática empieza apagada.
- La migración llena `phone_key` y las marcas de WhatsApp; el revisor diario anota los duplicados viejos la primera noche.
- `claims_hash` es opcional: los sitios que no lo mandan siguen igual.
- Dos PR: la primera trae teléfonos equivalentes, valores probados, la lista, el aviso, el ajuste y la unión automática; la segunda, las pestañas por canal en la ficha.

## 14. Clarificaciones
Decididas por mí el 2026-12-28 con la regla de Diego «Continúa automáticamente» (2026-12-24):
- P: ¿Unir solo va en contra de D7 («nunca automática, confirmada por humano»)? → R: D7 prohíbe unir por nombre y por datos sin verificar; la unión automática de esta spec es opt-in por el admin, solo con datos probados en los dos lados, reversible y auditada. Por defecto se mantiene D7 tal cual.
- P: ¿Variantes argentinas como Chatwoot (quitar el 9)? → R: no: `54` sin 9 es un fijo de otra persona. Se une solo la forma con 15, que es de móvil.
- P: ¿El correo del canal de correo cuenta como probado? → R: no, hasta que omni compruebe DKIM o SPF.
- P: ¿Sugerir por nombre parecido? → R: no (D7).
- P: ¿Qué queda al unir solo? → R: el contacto más antiguo; si un campo distinto del compartido choca, la unión espera a una persona.
- P: ¿Cuántas por hora? → R: hasta 50 por empresa, así un error en un sitio no une miles de golpe.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación

PR 1 (teléfonos equivalentes, valores probados, posibles duplicados y unión automática):
- Sin revisor diario: la migración anota como pares los duplicados que ya existían (fuente `scan`) y el índice único de `phone_key` impide que aparezcan nuevos. El revisor de §13 no hace falta.
- Los pares de fuente `agent` (el 409 del formulario) no se guardan: esa transacción se revierte. El formulario ya ofrece «Unir con ese contacto» (spec 0037), así que la persona tiene el camino igual.
- El ajuste «Unir solos los contactos con datos probados» está en la página **Contactos → Posibles duplicados**, no en Ajustes: es donde se ven los pares que afecta. Lo cambia quien tiene `tenant.update`; los demás lo ven sin poder cambiarlo.
- Quién «tiene» el valor compartido se decide en la base (con `phone_key`), no en Go: solo la base sabe que dos formas del mismo número son una.
- Las marcas de probado pasan al contacto que queda en cualquier unión, también las que hace una persona, si el valor que quedó es el probado.
- Un contacto nuevo que llega por WhatsApp nace con su teléfono marcado como probado.
- Deshacer una unión automática marca el par como «No son la misma persona»: no se vuelve a unir solo.

PR 2 (conversaciones por canal en la ficha):
- El conteo vive en conversaciones, que es dueño de esos datos: `GET /api/v1/conversations/channels?contact_id=` con el permiso `conversations.read`, en lugar de `GET /contacts/{id}/channels` con `contacts.read`. Así cuenta solo lo que la persona puede ver (sus bandejas y el alcance de su rol, spec 0056).
- El canal es el proveedor de la bandeja (whatsapp, email, webchat…). `GET /conversations?channel=` deja solo las bandejas de ese proveedor.
- Las pestañas aparecen cuando el contacto tiene conversaciones en dos canales o más; con uno solo, la lista va sin pestañas.
