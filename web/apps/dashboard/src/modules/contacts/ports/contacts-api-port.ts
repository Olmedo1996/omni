import type {
  Contact,
  ContactFields,
  ContactPage,
  ContactQuery,
  HistoryPage,
  Memory,
  Note,
  NotePage,
} from '../domain/contact';
import type { ContactDuplicate, ContactSettings, DuplicatePage } from '../domain/duplicate';
import type { ContactMerge, MergeInput, MergePreview, UndoMergeResult } from '../domain/merge';

/**
 * What the contacts use cases need from the backend, one method per endpoint (spec 0007 §8).
 * Failures reject with the errors of domain/errors.ts; a 401 rejects with UnauthenticatedError.
 */
export interface ContactsApiPort {
  list(query: ContactQuery, cursor: string | null): Promise<ContactPage>;
  get(id: string): Promise<Contact>;
  create(fields: Partial<ContactFields>): Promise<Contact>;
  update(id: string, fields: Partial<ContactFields>, version: number): Promise<Contact>;
  block(id: string, reason: string): Promise<Contact>;
  unblock(id: string): Promise<Contact>;
  delete(id: string): Promise<void>;
  restore(id: string): Promise<Contact>;
  erase(id: string): Promise<void>;
  listNotes(id: string, cursor: string | null): Promise<NotePage>;
  addNote(id: string, body: string): Promise<Note>;
  editNote(id: string, noteId: string, body: string): Promise<Note>;
  deleteNote(id: string, noteId: string): Promise<void>;
  listMemories(id: string): Promise<Memory[]>;
  addMemory(id: string, text: string): Promise<Memory>;
  editMemory(id: string, memoryId: string, text: string, version: number): Promise<Memory>;
  deleteMemory(id: string, memoryId: string): Promise<void>;
  listHistory(id: string, cursor: string | null): Promise<HistoryPage>;
  previewMerge(keptId: string, otherId: string): Promise<MergePreview>;
  merge(keptId: string, input: MergeInput): Promise<Contact>;
  listMerges(keptId: string): Promise<ContactMerge[]>;
  undoMerge(keptId: string, mergeId: string): Promise<UndoMergeResult>;
  listDuplicates(cursor: string | null): Promise<DuplicatePage>;
  contactDuplicates(id: string): Promise<ContactDuplicate[]>;
  dismissDuplicate(duplicateId: string): Promise<void>;
  getSettings(): Promise<ContactSettings>;
  saveSettings(settings: ContactSettings): Promise<ContactSettings>;
}
