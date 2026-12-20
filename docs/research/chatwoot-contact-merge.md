# Chatwoot: unir contactos duplicados

> Referencia de comportamiento para la spec 0037. Chatwoot v4.20.3. Solo se lee comportamiento, nunca `enterprise/`. Se cita como `ruta:línea @v4.20.3`.

## 1. Cómo se une a mano

- Un único endpoint, `POST /api/v1/accounts/:id/actions/contact_merge` con `base_contact_id` (el que queda) y `mergee_contact_id` (el que desaparece) (`config/routes.rb:74 @v4.20.3`, `app/controllers/api/v1/accounts/actions/contact_merges_controller.rb:5-24 @v4.20.3`).
- No tiene política propia: cualquier agente de la cuenta puede unir dos contactos (el controlador solo busca ambos en la cuenta, `contact_merges_controller.rb:26-28 @v4.20.3`).
- La interfaz está en la ficha del contacto, pestaña «Merge», y en el panel de contacto de la conversación: se busca el otro contacto por nombre, email, teléfono o identificador y se confirma (`app/javascript/dashboard/components-next/Contacts/ContactsSidebar/ContactMerge.vue:46-100 @v4.20.3`).
- El texto avisa que se unen atributos y conversaciones y que, ante conflicto, ganan los datos del contacto principal (`app/javascript/dashboard/i18n/locale/en/contact.json:262-289, 533-551 @v4.20.3`). No hay vista previa campo a campo.

## 2. Qué hace la unión

Todo en una transacción (`app/actions/contact_merge_action.rb:10-18 @v4.20.3`):

1. Comprueba que los dos contactos son de la cuenta (`:24-32`).
2. Mueve al contacto que queda las **conversaciones**, los **mensajes** enviados por el contacto, las **bandejas del contacto** (`contact_inboxes`, su identidad por canal) y las **notas** (`:34-48`).
3. Une los campos `identifier`, `name`, `email`, `phone_number`, `additional_attributes` y `custom_attributes`: los del contacto que queda ganan y los vacíos se completan con los del otro (`:54-61`). El tipo de contacto queda en el «más alto» de los dos (`:61, 68-70`).
4. **Borra** el contacto duplicado (`destroy!`, `:63`) y emite `contact.merged`, que el panel recibe por ActionCable (`:64`, `app/listeners/action_cable_listener.rb:114-116 @v4.20.3`).

No se puede deshacer: el contacto borrado y sus datos desaparecen. No queda registro de la unión salvo una línea en el log (`contact_merges_controller.rb:6-7 @v4.20.3`).

## 3. Uniones automáticas

- Cuando el widget o la API identifican a un visitante con `identifier`, email o teléfono que ya tiene otro contacto, Chatwoot **los une solo**, sin pedir confirmación (`app/actions/contact_identify_action.rb:13-19, 31-48 @v4.20.3`).
- Evita unir dos contactos con identificadores distintos (`:73-86`) y, si el email y el teléfono apuntan a contactos diferentes, no pisa el email (`:99-110`).
- En una bandeja web sin HMAC obligatorio, un visitante anónimo se une al contacto identificado con solo escribir su email o teléfono (`:88-97`). Es un riesgo conocido: cualquiera que sepa el email de un cliente puede pegarse a su historial.

## 4. Unicidad

- Email e identificador son únicos por cuenta (`db/schema.rb:871-872 @v4.20.3`); el teléfono no es único, así que un mismo número puede repetirse en dos contactos.

## 5. Qué tomamos y qué cambiamos

- Tomamos: una unión de dos en dos, desde la ficha del contacto, que mueve conversaciones, identidades por canal y notas en una transacción, y un evento en tiempo real.
- Cambiamos:
  - Vista previa con los dos valores de cada campo y la elección de cuál queda.
  - El duplicado no se borra: queda marcado como unido, con su historial, y la unión se puede **deshacer** durante un tiempo (decisión D7 del plan: «confirmada por humano, reversible y auditada»).
  - Nunca se une solo: la sugerencia aparece cuando alguien intenta poner un email o teléfono que ya es de otro contacto.
  - Solo admins y supervisores unen; queda en el historial de ambos contactos.
  - Reglas para lo que Chatwoot no contempla: conversación abierta en la misma bandeja, contactos bloqueados o borrados, y uniones simultáneas.
