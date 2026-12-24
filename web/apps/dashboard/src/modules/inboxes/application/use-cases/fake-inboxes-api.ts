import type { InboxesApiPort } from '../../ports/inboxes-api-port';

const notFaked = (name: string) => () => Promise.reject(new Error(`${name} not faked`));

/** A port whose methods reject unless the test overrides them. Only for tests. */
export function fakeInboxesApi(overrides: Partial<InboxesApiPort> = {}): InboxesApiPort {
  const names: (keyof InboxesApiPort)[] = [
    'listProviders',
    'listInboxes',
    'getInbox',
    'createInbox',
    'updateInbox',
    'listMembers',
    'addMembers',
    'removeMember',
    'updateMember',
    'disconnect',
    'reconnect',
    'replaceCredentials',
    'registerWebhook',
    'archive',
    'listEmailOAuthProviders',
    'startEmailOAuth',
  ];
  return Object.fromEntries(names.map((n) => [n, overrides[n] ?? notFaked(n)])) as unknown as InboxesApiPort;
}
