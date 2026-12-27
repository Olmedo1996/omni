import { describe, expect, it, vi } from 'vitest';

import type { Inbox } from '../../domain/inbox';
import { fakeInboxesApi } from './fake-inboxes-api';
import {
  createCreateInbox,
  createListInboxes,
  createReconnectInbox,
  createReplaceInboxCredentials,
  createUpdateInbox,
} from './inboxes';

const inbox = (name: string, archived = false): Inbox => ({
  id: name,
  name,
  replyPolicy: 'open',
  reopenWindowDays: 7,
  senderNameStyle: 'friendly',
  businessName: null,
  version: 1,
  archived,
  memberCount: 0,
  myAccess: 'admin',
  connection: {
    provider: 'dev_fake',
    status: 'active',
    connectedAt: null,
    disconnectedAt: null,
    webhookUrl: null,
    verifyToken: null,
    credentialsState: 'ok',
    webhookRegistration: null,
  },
  createdAt: new Date(0),
  healthState: 'ok',
  silenceAlertHours: null,
  autoAssign: false,
  autoAssignMaxPerAgent: null,
  incomingFileKinds: ['image', 'audio', 'video', 'document'],
  humanAgentTag: false,
  commentsEnabled: false,
});

describe('inboxes use cases', () => {
  it('lists active inboxes first, then by name', async () => {
    const list = createListInboxes(
      fakeInboxesApi({ listInboxes: async () => [inbox('Zeta'), inbox('Alfa', true), inbox('Beta')] }),
    );
    expect((await list(true)).map((i) => i.name)).toEqual(['Beta', 'Zeta', 'Alfa']);
  });

  it('trims the name, drops empty fields and repeated members when creating', async () => {
    const createInbox = vi.fn(async () => inbox('X'));
    await createCreateInbox(fakeInboxesApi({ createInbox }))({
      provider: 'dev_fake',
      name: '  Ventas ',
      config: { account: 'a1', extra: '  ' },
      credentials: { token: 't', empty: '' },
      businessName: '   ',
      memberIds: ['u1', 'u1', 'u2'],
    });
    expect(createInbox).toHaveBeenCalledWith({
      provider: 'dev_fake',
      name: 'Ventas',
      config: { account: 'a1' },
      credentials: { token: 't' },
      businessName: null,
      memberIds: ['u1', 'u2'],
    });
  });

  it('sends only what changed, trimmed, with the version', async () => {
    const updateInbox = vi.fn(async () => inbox('X'));
    await createUpdateInbox(fakeInboxesApi({ updateInbox }))('i1', { name: ' Soporte ', businessName: ' ' }, 4);
    expect(updateInbox).toHaveBeenCalledWith(
      'i1',
      {
        name: 'Soporte',
        businessName: null,
        replyPolicy: undefined,
        reopenWindowDays: undefined,
        senderNameStyle: undefined,
      },
      4,
    );
  });

  it('does not send empty credential fields when reconnecting', async () => {
    const reconnect = vi.fn(async () => inbox('X'));
    await createReconnectInbox(fakeInboxesApi({ reconnect }))('i1', {
      config: { account: 'a1' },
      credentials: { token: '' },
    });
    expect(reconnect).toHaveBeenCalledWith('i1', { config: { account: 'a1' }, credentials: {} });
  });

  it('sends only the typed secrets when replacing the credentials', async () => {
    const replaceCredentials = vi.fn(async () => inbox('X'));
    await createReplaceInboxCredentials(fakeInboxesApi({ replaceCredentials }))('i1', {
      access_token: 'EAAG',
      app_secret: ' ',
    });
    expect(replaceCredentials).toHaveBeenCalledWith('i1', { access_token: 'EAAG' });
  });
});
