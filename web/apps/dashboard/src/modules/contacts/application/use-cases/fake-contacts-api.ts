import type { ContactsApiPort } from '../../ports/contacts-api-port';

const notFaked = (name: string) => () => Promise.reject(new Error(`${name} not faked`));

/** A port whose methods reject unless the test overrides them. Only for tests. */
export function fakeContactsApi(overrides: Partial<ContactsApiPort> = {}): ContactsApiPort {
  const names: (keyof ContactsApiPort)[] = [
    'list',
    'get',
    'create',
    'update',
    'block',
    'unblock',
    'delete',
    'restore',
    'erase',
    'listNotes',
    'addNote',
    'editNote',
    'deleteNote',
    'listMemories',
    'addMemory',
    'editMemory',
    'deleteMemory',
    'listHistory',
    'previewMerge',
    'merge',
    'listMerges',
    'undoMerge',
    'listDuplicates',
    'contactDuplicates',
    'dismissDuplicate',
    'getSettings',
    'saveSettings',
  ];
  return Object.fromEntries(names.map((n) => [n, overrides[n] ?? notFaked(n)])) as unknown as ContactsApiPort;
}
