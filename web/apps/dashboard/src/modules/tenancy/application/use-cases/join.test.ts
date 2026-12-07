import { describe, expect, it, vi } from 'vitest';

import { InvalidInvitationError } from '../../domain/errors';
import type { InvitationTokenStore, SessionPort } from '../../ports/session-port';
import { fakeTenancyApi } from './fake-tenancy-api';
import { createAcceptInvitation, createOpenInvitation } from './join';

function memoryStore(initial: string | null = null): InvitationTokenStore {
  let v = initial;
  return {
    get: () => v,
    set: (t) => {
      v = t;
    },
    clear: () => {
      v = null;
    },
  };
}

const session = (has: boolean): SessionPort => ({ hasSession: async () => has, logout: async () => {} });
const preview = {
  tenantName: 'Acme',
  inviterName: 'Ana',
  email: 'zoe@example.com',
  role: 'agent' as const,
  accountState: 'none' as const,
};

describe('invitation token', () => {
  it('keeps the token of the link for after the login', async () => {
    const store = memoryStore();
    const previewInvitation = vi.fn(async () => preview);
    const open = createOpenInvitation(fakeTenancyApi({ previewInvitation }), session(false), store);
    expect(await open('tok')).toEqual({ preview, hasSession: false });
    // Back from the login, without the token in the URL.
    await open(undefined);
    expect(previewInvitation).toHaveBeenLastCalledWith('tok');
    expect(store.get()).toBe('tok');
  });

  it('forgets an invalid token', async () => {
    const store = memoryStore('old');
    const open = createOpenInvitation(
      fakeTenancyApi({ previewInvitation: async () => Promise.reject(new InvalidInvitationError()) }),
      session(false),
      store,
    );
    await expect(open(undefined)).rejects.toBeInstanceOf(InvalidInvitationError);
    expect(store.get()).toBeNull();
  });

  it('without a token is an invalid invitation', async () => {
    const open = createOpenInvitation(fakeTenancyApi(), session(true), memoryStore());
    await expect(open(undefined)).rejects.toBeInstanceOf(InvalidInvitationError);
  });

  it('forgets the token once accepted', async () => {
    const store = memoryStore('tok');
    const accept = createAcceptInvitation(
      fakeTenancyApi({ acceptInvitation: async () => ({ id: 't1', name: 'Acme', role: 'agent' }) }),
      store,
    );
    expect((await accept()).name).toBe('Acme');
    expect(store.get()).toBeNull();
  });
});
