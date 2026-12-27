// Messages with options (spec 0062): buttons, lists and quick replies. Loaded with the inbox,
// the saved replies and the rules.
export const options = {
  open: 'Options',
  openHint: 'Add options so the customer answers with a tap',
  title: 'Options for the customer',
  remove: 'Remove options',
  add: 'Add option',
  removeOne: 'Remove option {{n}}',
  itemTitle: 'Option {{n}}',
  itemTitlePlaceholder: 'E.g.: Sales',
  itemDescription: 'Description of option {{n}} (optional)',
  itemDescriptionPlaceholder: 'Shown below it, only in lists',
  listButton: 'Text of the list button',
  listButtonPlaceholder: 'Ver opciones',
  count: '{{n}} of {{max}}',
  look: {
    buttons: 'The customer will see buttons.',
    list: 'The customer will see a list that opens with a button.',
    text: 'This channel has no buttons: the customer will see the text with numbered options and can answer with the number.',
    unknown:
      'On WhatsApp, up to 3 options without a description show as buttons; otherwise as a list. On other channels, as buttons or as numbered text.',
  },
  problems: {
    empty: 'Write the text of the option.',
    too_long: 'At most {{max}} characters.',
    duplicate: 'Another option already has this text.',
    count: 'You can add 1 to {{max}} options.',
    body: 'Write the message that goes with the options (at most {{max}} characters).',
    alone: 'Options go with text alone: remove the files and the quote to send them.',
  },
  sent: 'Options sent',
  chosen: 'Chose: {{title}}',
  chosenLast: 'Chosen',
  noneChosen: 'Not chosen yet',
  errors: {
    options_with_files: 'Options go with text alone, without files or a quote.',
    options_not_allowed: 'Only a message to the customer can carry options.',
  },
  rules: {
    toggle: 'With options',
  },
};
