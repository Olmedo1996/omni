import type { Translation } from '../../translation';
import type { memories as es } from '../es/memories';

// What the AI remembers of a contact (spec 0064). Loads with the contact page and the
// conversation panel.
export const memories = {
  title: 'What the AI remembers',
  hint: 'The AI notes these when a conversation is resolved and uses them in its replies. It never changes what you write or edit.',
  empty: 'It does not remember anything about this contact yet.',
  loadError: 'We could not load what the AI remembers.',
  byAI: 'AI',
  byPerson: 'Team',
  whoWhen: '{{name}} · {{date}}',
  add: 'Add',
  newLabel: 'New memory',
  newPlaceholder: 'For example: prefers to be contacted in the afternoon',
  editLabel: 'Edit memory',
  edit: 'Edit',
  editOne: 'Edit “{{text}}”',
  delete: 'Delete',
  deleteOne: 'Delete “{{text}}”',
  deleted: 'You deleted a memory.',
  undo: 'Undo',
  save: 'Save',
  cancel: 'Cancel',
  changed: 'Someone changed this memory while you were editing it. Open it again to see the latest.',
} satisfies Translation<typeof es>;
