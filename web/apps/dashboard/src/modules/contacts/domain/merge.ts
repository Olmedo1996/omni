// Merging two contacts (spec 0037). Plain data: no framework, no HTTP.

import type { Contact, PersonRef } from './contact';

/** Which of the two contacts gives the value of a field. */
export type MergePick = 'kept' | 'other';

export interface MergePicks {
  name: MergePick;
  email: MergePick;
  phone: MergePick;
}

export const MERGE_FIELDS = ['name', 'email', 'phone'] as const;
export type MergeField = (typeof MERGE_FIELDS)[number];

export interface MergeSide {
  contact: Contact;
  conversations: number;
  notes: number;
}

export interface InboxRef {
  id: string;
  name: string;
}

/** Both contacts before a merge, as the server sees them. */
export interface MergePreview {
  kept: MergeSide;
  other: MergeSide;
  /** The contact with more conversations. */
  suggestedKeptId: string;
  picks: MergePicks;
  /** Inboxes where both have an active conversation: merging is refused until one is resolved. */
  conflictInboxes: InboxRef[];
}

export interface MergeInput {
  otherId: string;
  keptVersion: number;
  otherVersion: number;
  picks: MergePicks;
}

/** A merge into a contact that can still be undone. */
export interface ContactMerge {
  id: string;
  mergedId: string;
  mergedName: string | null;
  /** Who merged; null when omni merged on its own (spec 0065). */
  actor: PersonRef | null;
  automatic: boolean;
  createdAt: Date;
  undoUntil: Date;
}

export interface UndoMergeResult {
  kept: Contact;
  restored: Contact;
  /** Fields of the restored contact left empty because another contact took the value. */
  clearedFields: string[];
}

/** The proposal of the preview: the kept value, or the other's when the kept one is empty. */
export function proposePicks(kept: Contact, other: Contact): MergePicks {
  const pick = (k: string | null, o: string | null): MergePick => (!k && o ? 'other' : 'kept');
  return {
    name: pick(kept.name, other.name),
    email: pick(kept.email, other.email),
    phone: pick(kept.phone, other.phone),
  };
}

/** The value a field ends with. */
export function mergedValue(kept: Contact, other: Contact, field: MergeField, pick: MergePick): string | null {
  return pick === 'other' ? other[field] : kept[field];
}

/** The providers of the identities that move, without repeats ("whatsapp", "email"). */
export function movingProviders(other: Contact): string[] {
  return [...new Set(other.identities.map((i) => i.provider))];
}
