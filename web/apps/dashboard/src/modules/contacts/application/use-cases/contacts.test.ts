import { describe, expect, it, vi } from 'vitest';

import type { ContactQuery } from '../../domain/contact';
import { createAddNote, createEditNote, createListContacts, createUpdateContact } from './contacts';
import { fakeContactsApi } from './fake-contacts-api';

const query: ContactQuery = { q: '', sort: 'name', blocked: false, deleted: false };

describe('contacts use cases', () => {
  it('does not search for fewer than two characters', async () => {
    const list = vi.fn(async () => ({ items: [], nextCursor: null }));
    const search = createListContacts(fakeContactsApi({ list }));
    await search({ ...query, q: ' a ' });
    await search({ ...query, q: '  an ' }, 'cursor-1');
    expect(list).toHaveBeenNthCalledWith(1, { ...query, q: '' }, null);
    expect(list).toHaveBeenNthCalledWith(2, { ...query, q: 'an' }, 'cursor-1');
  });

  it('passes the version of the contact on when updating', async () => {
    const update = vi.fn();
    await createUpdateContact(fakeContactsApi({ update }))('c1', { name: 'Ana' }, 4);
    expect(update).toHaveBeenCalledWith('c1', { name: 'Ana' }, 4);
  });

  it('trims the text of a note when adding and editing', async () => {
    const addNote = vi.fn();
    const editNote = vi.fn();
    const api = fakeContactsApi({ addNote, editNote });
    await createAddNote(api)('c1', '  hello \n');
    await createEditNote(api)('c1', 'n1', ' bye ');
    expect(addNote).toHaveBeenCalledWith('c1', 'hello');
    expect(editNote).toHaveBeenCalledWith('c1', 'n1', 'bye');
  });
});
