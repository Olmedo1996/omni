// Possible duplicates and the contact settings (spec 0065). Plain data: no framework, no HTTP.

/** One of the two contacts of a possible duplicate. */
export interface DuplicateContact {
  id: string;
  name: string | null;
  email: string | null;
  phone: string | null;
}

export type DuplicateReason = 'phone' | 'email';
export type DuplicateSource = 'channel' | 'ai' | 'widget' | 'agent' | 'scan';

/** Two contacts that share a phone (in any of its forms) or an email. Never by name. */
export interface ContactDuplicate {
  id: string;
  contacts: [DuplicateContact, DuplicateContact];
  reason: DuplicateReason;
  /** The shared value. */
  value: string;
  source: DuplicateSource;
  createdAt: Date;
}

export interface DuplicatePage {
  items: ContactDuplicate[];
  /** Open pairs of the company. */
  total: number;
  nextCursor: string | null;
}

/** The contact settings of the company. */
export interface ContactSettings {
  /** Merge, without a person, two contacts whose shared value both proved by a channel. */
  autoMerge: boolean;
  /** 0 until the settings were saved once. */
  version: number;
}

/** The contact of a pair that is not `id`. */
export function otherOf(d: ContactDuplicate, id: string): DuplicateContact {
  return d.contacts[0].id === id ? d.contacts[1] : d.contacts[0];
}
