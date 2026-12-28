# Chatwoot: unión automática de contactos

> Referencia de comportamiento para la spec 0065. Chatwoot v4.21.0. Solo se lee comportamiento, nunca `enterprise/`. Se cita como `ruta:línea @v4.21.0`. Complementa [chatwoot-contact-merge.md](./chatwoot-contact-merge.md), que cubre la unión a mano.

## 1. Cuándo un mensaje nuevo cae en un contacto que ya existe

- Al llegar alguien por una bandeja donde no tiene identidad, Chatwoot busca un contacto de la cuenta por `identifier`, después por email y después por teléfono, y si lo encuentra le agrega la identidad de esa bandeja en lugar de crear otro (`app/builders/contact_inbox_with_contact_builder.rb:27-32, 72-117 @v4.21.0`).
- En Instagram busca además un contacto que ya escribió por la página de Facebook con el mismo id (`:84-95`).
- Con un choque entre dos transacciones vuelve a buscar (`:9-13`).

omni hace lo mismo desde la spec 0007: identidad, después teléfono y después email (`internal/modules/contacts/app/resolve.go`).

## 2. Variantes del mismo teléfono

WhatsApp puede mandar un número con otra forma que la que se guardó a mano. Chatwoot prueba variantes por país (`app/services/whatsapp/phone_number_normalization_service.rb:1-80 @v4.21.0`):

- **Brasil**: los móviles viejos de 8 dígitos ganaron un 9 adelante. Une `55 DDD 8 dígitos` con `55 DDD 9 + 8 dígitos`, solo si los 8 dígitos son de móvil (empiezan con 6 a 9); los fijos (2 a 5) no se tocan (`phone_normalizers/brazil_phone_normalizer.rb @v4.21.0`).
- **México**: WhatsApp agrega un 1 después del 52 en los números de 13 dígitos. Une `521 + 10 dígitos` con `52 + 10 dígitos` (`phone_normalizers/mexico_phone_normalizer.rb @v4.21.0`).
- **Argentina**: WhatsApp manda `549…`. Chatwoot normaliza la identidad de la bandeja quitando el 9, pero **no** lo usa para encontrar contactos, porque `54` sin el 9 puede ser un fijo de otra persona (`phone_normalizers/argentina_phone_normalizer.rb @v4.21.0`, comentario «No #variants override»).
- Las variantes se prueban en orden y gana la forma exacta (`phone_number_normalization_service.rb:30-40`).

Lo que no cubre: el móvil argentino escrito a mano con el 15 (`+54 11 15 5555 0301`), que es la forma más común en la Argentina y no se confunde con un fijo.

## 3. Unión al identificar al visitante del widget

- `ContactIdentifyAction` une solo, sin preguntar, cuando el widget o la API identifican al visitante con un `identifier`, email o teléfono que ya tiene otro contacto (`app/actions/contact_identify_action.rb:13-48 @v4.21.0`).
- En una bandeja web sin HMAC obligatorio, un visitante anónimo se une a un contacto identificado con solo escribir su email o teléfono (`:88-97`). Es el riesgo que la spec 0037 ya evitó en omni.
- Desde la v4.21 hay **valores verificados** (`verified_attributes`, `app/models/concerns/verifiable_attributes.rb @v4.21.0`): cada valor que vino de una fuente de confianza (hoy solo un JWT del sitio) guarda una huella del valor, y la marca deja de contar si el valor cambia. Un contacto con un valor verificado no se une por lo que escribe un visitante (`contact_identify_action.rb:73-79`).
- La identidad firmada se une al contacto que ya tiene ese identificador, y resuelve los choques de email y teléfono con un candado por cuenta (`app/actions/contact_identity/verified_identify_action.rb:1-60 @v4.21.0`).

## 4. Lo que Chatwoot no tiene

- Una lista de **posibles duplicados** para revisar: los duplicados que no se unen solos quedan ocultos hasta que alguien los busca.
- Una forma de decir «no son la misma persona» para que no vuelva a sugerirse.
- Un ajuste por empresa para decidir si se une solo o no: siempre une.
- Deshacer una unión automática (la unión borra el duplicado, ver la investigación de la spec 0037).
- En el perfil del contacto, las conversaciones separadas por canal.

## 5. Qué tomamos y qué cambiamos

- **Tomamos**: variantes de Brasil y México; la idea de que un valor probado por una fuente de confianza vale más que uno escrito, con una marca que deja de contar si el valor cambia.
- **Cambiamos**:
  - Argentina: unimos `549 + área + número` con el mismo móvil escrito con el 15, que solo se usa en móviles. No unimos `54 + área` sin 9 ni 15.
  - Nunca une solo por lo que escribe una persona o un visitante. Solo une solo si el admin lo enciende y los dos contactos tienen el valor probado por un canal.
  - Todo lo demás va a **Posibles duplicados**, donde una persona une con la vista previa de la spec 0037 o marca «No son la misma persona».
  - Toda unión, también la automática, se puede deshacer durante 7 días y queda en la auditoría.
