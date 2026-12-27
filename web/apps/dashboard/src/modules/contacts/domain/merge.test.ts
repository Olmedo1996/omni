import { describe, expect, it } from 'vitest';

import type { Contact } from './contact';
import { mergedValue, movingProviders, proposePicks } from './merge';

const contact = (over: Partial<Contact> = {}): Contact => ({
  id: 'c1',
  name: null,
  email: null,
  phone: null,
  blocked: false,
  deleted: false,
  marketingConsent: 'unknown',
  createdAt: new Date(0),
  blockedAt: null,
  blockedBy: null,
  blockReason: null,
  erased: false,
  version: 1,
  identities: [],
  updatedAt: new Date(0),
  mergedIntoId: null,
  mergedAt: null,
  customAttributes: {},
  ...over,
});
const identity = (provider: string) => ({ id: provider, provider, label: '', externalId: 'x', createdAt: new Date(0) });

describe('merge', () => {
  it('proposes the kept value, or the other one when the kept one is empty', () => {
    const kept = contact({ name: 'Ana', email: null });
    const other = contact({ id: 'c2', name: 'Ana L.', email: 'ana@example.com' });
    expect(proposePicks(kept, other)).toEqual({ name: 'kept', email: 'other', phone: 'kept' });
    expect(mergedValue(kept, other, 'email', 'other')).toBe('ana@example.com');
    expect(mergedValue(kept, other, 'name', 'kept')).toBe('Ana');
  });

  it('names each channel that moves once', () => {
    const other = contact({ identities: [identity('whatsapp'), identity('email'), identity('whatsapp')] });
    expect(movingProviders(other)).toEqual(['whatsapp', 'email']);
  });
});
