import type {
  Contact,
  ContactFields,
  ContactPage,
  ContactQuery,
  HistoryPage,
  Note,
  NotePage,
} from '../../domain/contact';
import type { ContactsApiPort } from '../../ports/contacts-api-port';

export type ListContacts = (query: ContactQuery, cursor?: string | null) => Promise<ContactPage>;
export type GetContact = (id: string) => Promise<Contact>;
export type CreateContact = (fields: Partial<ContactFields>) => Promise<Contact>;
export type UpdateContact = (id: string, fields: Partial<ContactFields>, version: number) => Promise<Contact>;
export type BlockContact = (id: string, reason: string) => Promise<Contact>;
export type UnblockContact = (id: string) => Promise<Contact>;
export type DeleteContact = (id: string) => Promise<void>;
export type RestoreContact = (id: string) => Promise<Contact>;
export type EraseContact = (id: string) => Promise<void>;
export type ListNotes = (id: string, cursor?: string | null) => Promise<NotePage>;
export type AddNote = (id: string, body: string) => Promise<Note>;
export type EditNote = (id: string, noteId: string, body: string) => Promise<Note>;
export type DeleteNote = (id: string, noteId: string) => Promise<void>;
export type ListHistory = (id: string, cursor?: string | null) => Promise<HistoryPage>;

/** Searches shorter than two characters are not sent: the server asks for at least two. */
export const MIN_SEARCH = 2;

export function createListContacts(api: ContactsApiPort): ListContacts {
  return (query, cursor = null) => {
    const q = query.q.trim();
    return api.list({ ...query, q: q.length >= MIN_SEARCH ? q : '' }, cursor);
  };
}

export function createGetContact(api: ContactsApiPort): GetContact {
  return (id) => api.get(id);
}

export function createCreateContact(api: ContactsApiPort): CreateContact {
  return (fields) => api.create(fields);
}

/** The version comes from the contact the person is looking at: the server rejects an old one. */
export function createUpdateContact(api: ContactsApiPort): UpdateContact {
  return (id, fields, version) => api.update(id, fields, version);
}

export function createBlockContact(api: ContactsApiPort): BlockContact {
  return (id, reason) => api.block(id, reason);
}

export function createUnblockContact(api: ContactsApiPort): UnblockContact {
  return (id) => api.unblock(id);
}

export function createDeleteContact(api: ContactsApiPort): DeleteContact {
  return (id) => api.delete(id);
}

export function createRestoreContact(api: ContactsApiPort): RestoreContact {
  return (id) => api.restore(id);
}

/** Irreversible. The confirmation is the screen's job; the server also asks for `confirm: true`. */
export function createEraseContact(api: ContactsApiPort): EraseContact {
  return (id) => api.erase(id);
}

export function createListNotes(api: ContactsApiPort): ListNotes {
  return (id, cursor = null) => api.listNotes(id, cursor);
}

export function createAddNote(api: ContactsApiPort): AddNote {
  return (id, body) => api.addNote(id, body.trim());
}

export function createEditNote(api: ContactsApiPort): EditNote {
  return (id, noteId, body) => api.editNote(id, noteId, body.trim());
}

export function createDeleteNote(api: ContactsApiPort): DeleteNote {
  return (id, noteId) => api.deleteNote(id, noteId);
}

export function createListHistory(api: ContactsApiPort): ListHistory {
  return (id, cursor = null) => api.listHistory(id, cursor);
}
