// Mensajes con opciones (spec 0062): botones, listas y respuestas rápidas. Cargan con la
// bandeja, las respuestas guardadas y las reglas.
export const options = {
  open: 'Opciones',
  openHint: 'Añade opciones para que el cliente responda con un toque',
  title: 'Opciones para el cliente',
  remove: 'Quitar opciones',
  add: 'Añadir opción',
  removeOne: 'Quitar la opción {{n}}',
  itemTitle: 'Opción {{n}}',
  itemTitlePlaceholder: 'Ej.: Ventas',
  itemDescription: 'Descripción de la opción {{n}} (opcional)',
  itemDescriptionPlaceholder: 'Se muestra debajo, solo en listas',
  listButton: 'Texto del botón de la lista',
  listButtonPlaceholder: 'Ver opciones',
  count: '{{n}} de {{max}}',
  look: {
    buttons: 'El cliente verá botones.',
    list: 'El cliente verá una lista que se abre con un botón.',
    text: 'Este canal no tiene botones: el cliente verá el texto con las opciones numeradas y podrá responder con el número.',
    unknown:
      'En WhatsApp, hasta 3 opciones sin descripción se ven como botones; si no, como lista. En otros canales, como botones o como texto numerado.',
  },
  problems: {
    empty: 'Escribe el texto de la opción.',
    too_long: 'Máximo {{max}} caracteres.',
    duplicate: 'Ya hay otra opción con este texto.',
    count: 'Puedes poner de 1 a {{max}} opciones.',
    body: 'Escribe el mensaje que acompaña a las opciones (máximo {{max}} caracteres).',
    alone: 'Las opciones van solo con texto: quita los archivos y la cita para enviarlas.',
  },
  sent: 'Opciones enviadas',
  chosen: 'Eligió: {{title}}',
  chosenLast: 'Elegida',
  noneChosen: 'Sin elegir todavía',
  errors: {
    options_with_files: 'Las opciones van solo con texto, sin archivos ni cita.',
    options_not_allowed: 'Solo un mensaje al cliente puede llevar opciones.',
  },
  rules: {
    toggle: 'Con opciones',
  },
};
