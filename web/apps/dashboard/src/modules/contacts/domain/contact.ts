// What the contacts screens work with (spec 0007). Plain data: no framework, no HTTP.

export interface PersonRef {
  userId: string;
  displayName: string;
}

export interface Identity {
  id: string;
  provider: string;
  /** The name of the inbox the connection feeds; may be empty. */
  label: string;
  externalId: string;
  createdAt: Date;
}

/** A row of the list. */
export interface ContactSummary {
  id: string;
  name: string | null;
  email: string | null;
  phone: string | null;
  blocked: boolean;
  deleted: boolean;
  createdAt: Date;
}

export interface Contact extends ContactSummary {
  blockedAt: Date | null;
  blockedBy: PersonRef | null;
  blockReason: string | null;
  /** The personal data was removed for good. */
  erased: boolean;
  version: number;
  identities: Identity[];
  updatedAt: Date;
  /** Set when the contact was merged into another one (spec 0037): its page leads there. */
  mergedIntoId: string | null;
  mergedAt: Date | null;
  /** Its custom attribute values (spec 0038): key → number, boolean or string. */
  customAttributes: Record<string, unknown>;
  /** Whether it agreed to receive campaigns (spec 0059). */
  marketingConsent: 'unknown' | 'granted' | 'revoked';
}

export interface ContactPage {
  items: ContactSummary[];
  /** Null on the last page. */
  nextCursor: string | null;
}

export type ContactSort = 'name' | 'recent';

export interface ContactQuery {
  q: string;
  sort: ContactSort;
  blocked: boolean;
  deleted: boolean;
  /** The filter of spec 0038 as JSON. */
  filter?: string;
}

/** Fields of a contact a person can type. An empty string clears the field. */
export interface ContactFields {
  name: string;
  email: string;
  phone: string;
}

export interface Note {
  id: string;
  body: string;
  author: PersonRef;
  createdAt: Date;
  editedAt: Date | null;
}

/** Longest memory text the server keeps (spec 0064). */
export const MAX_MEMORY_CHARS = 300;

/** A short fact the AI remembers of a contact (spec 0064): learned by the AI or written by a person. */
export interface Memory {
  id: string;
  text: string;
  source: 'ai' | 'person';
  /** Who wrote or last edited it; null for the AI's own. */
  updatedBy: PersonRef | null;
  /** The conversation the AI learned it from, while it exists. */
  conversationId: string | null;
  version: number;
  createdAt: Date;
  updatedAt: Date;
}

export interface NotePage {
  items: Note[];
  nextCursor: string | null;
}

export type EventKind =
  | 'created'
  | 'updated'
  | 'blocked'
  | 'unblocked'
  | 'deleted'
  | 'restored'
  | 'restored_by_message'
  | 'erased'
  /** Custom attribute values changed (spec 0038); `fields` names their keys. */
  | 'attributes_changed'
  | 'merged'
  | 'unmerged';

/** Another contact named in a history entry (spec 0037). */
export interface ContactRef {
  id: string;
  name: string | null;
}

export interface HistoryEntry {
  id: string;
  kind: EventKind;
  /** Names of the fields that changed (only for `updated`), never their values. */
  fields: string[];
  /** Null when the system did it. */
  actor: PersonRef | null;
  createdAt: Date;
  /** For merged and unmerged: the other contact of the merge. */
  otherContact: ContactRef | null;
  mergeId: string | null;
}

export interface HistoryPage {
  items: HistoryEntry[];
  nextCursor: string | null;
}

export type Permission = 'read' | 'write' | 'block' | 'merge' | 'delete' | 'erase';

/**
 * Same matrix as the backend (spec 0007 §7). It only shows or hides actions: the server decides.
 * `role` is whatever the company says about the person; unknown roles can do nothing.
 */
export function can(role: string | undefined, permission: Permission): boolean {
  switch (permission) {
    case 'read':
    case 'write':
      return role === 'admin' || role === 'supervisor' || role === 'agent';
    case 'block':
    case 'merge':
      return role === 'admin' || role === 'supervisor';
    case 'delete':
    case 'erase':
      return role === 'admin';
  }
}

/** What a contact is called on screen: its name, else its email or phone; empty when erased. */
export function displayName(c: Pick<ContactSummary, 'name' | 'email' | 'phone'>): string {
  return c.name || c.email || c.phone || '';
}
