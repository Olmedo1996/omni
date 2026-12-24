import type { EmailOAuthProvider } from '../../domain/email';
import type { Inbox, InboxChanges, InboxMember, NewInbox, Provider, Reconnection } from '../../domain/inbox';
import type { InboxesApiPort } from '../../ports/inboxes-api-port';

export type ListProviders = () => Promise<Provider[]>;
export type ListInboxes = (includeArchived?: boolean) => Promise<Inbox[]>;
export type GetInbox = (id: string) => Promise<Inbox>;
export type CreateInbox = (input: NewInbox) => Promise<Inbox>;
export type UpdateInbox = (id: string, changes: InboxChanges, version: number) => Promise<Inbox>;
export type ListInboxMembers = (id: string) => Promise<InboxMember[]>;
export type AddInboxMembers = (id: string, userIds: string[]) => Promise<InboxMember[]>;
export type RemoveInboxMember = (id: string, userId: string) => Promise<void>;
export type UpdateInboxMember = (id: string, userId: string, autoAssign: boolean) => Promise<InboxMember[]>;
export type DisconnectInbox = (id: string) => Promise<void>;
export type ReconnectInbox = (id: string, input: Reconnection) => Promise<Inbox>;
export type ReplaceInboxCredentials = (id: string, credentials: Record<string, string>) => Promise<Inbox>;
export type RegisterInboxWebhook = (id: string) => Promise<Inbox>;
export type ArchiveInbox = (id: string) => Promise<void>;
export type ListEmailOAuthProviders = () => Promise<EmailOAuthProvider[]>;
export type StartEmailOAuth = (provider: EmailOAuthProvider, inboxId?: string) => Promise<string>;

const byName =
  <T>(name: (v: T) => string) =>
  (a: T, b: T) =>
    name(a).localeCompare(name(b));

export function createListProviders(api: InboxesApiPort): ListProviders {
  return () => api.listProviders();
}

/** Active inboxes first, each group by name. */
export function createListInboxes(api: InboxesApiPort): ListInboxes {
  return async (includeArchived = false) =>
    (await api.listInboxes(includeArchived)).sort(
      (a, b) => Number(a.archived) - Number(b.archived) || a.name.localeCompare(b.name),
    );
}

export function createGetInbox(api: InboxesApiPort): GetInbox {
  return (id) => api.getInbox(id);
}

/**
 * Creates the inbox. The credentials go to the server and are not kept anywhere: not in the result
 * (the server does not return them), not in a cache. Empty fields are not sent.
 */
export function createCreateInbox(api: InboxesApiPort): CreateInbox {
  return (input) =>
    api.createInbox({
      ...input,
      name: input.name.trim(),
      config: withoutEmpty(input.config),
      credentials: withoutEmpty(input.credentials),
      businessName: input.businessName?.trim() || null,
      memberIds: [...new Set(input.memberIds)],
    });
}

export function createUpdateInbox(api: InboxesApiPort): UpdateInbox {
  return (id, changes, version) =>
    api.updateInbox(
      id,
      {
        ...changes,
        name: changes.name === undefined ? undefined : changes.name.trim(),
        businessName: changes.businessName === undefined ? undefined : changes.businessName?.trim() || null,
      },
      version,
    );
}

export function createListInboxMembers(api: InboxesApiPort): ListInboxMembers {
  return async (id) => (await api.listMembers(id)).sort(byName((m) => m.displayName));
}

export function createAddInboxMembers(api: InboxesApiPort): AddInboxMembers {
  return async (id, userIds) => (await api.addMembers(id, [...new Set(userIds)])).sort(byName((m) => m.displayName));
}

export function createRemoveInboxMember(api: InboxesApiPort): RemoveInboxMember {
  return (id, userId) => api.removeMember(id, userId);
}

export function createUpdateInboxMember(api: InboxesApiPort): UpdateInboxMember {
  return async (id, userId, autoAssign) =>
    (await api.updateMember(id, userId, autoAssign)).sort(byName((m) => m.displayName));
}

export function createDisconnectInbox(api: InboxesApiPort): DisconnectInbox {
  return (id) => api.disconnect(id);
}

export function createReconnectInbox(api: InboxesApiPort): ReconnectInbox {
  return (id, input) =>
    api.reconnect(id, { config: withoutEmpty(input.config), credentials: withoutEmpty(input.credentials) });
}

export function createReplaceInboxCredentials(api: InboxesApiPort): ReplaceInboxCredentials {
  return (id, credentials) => api.replaceCredentials(id, withoutEmpty(credentials));
}

export function createRegisterInboxWebhook(api: InboxesApiPort): RegisterInboxWebhook {
  return (id) => api.registerWebhook(id);
}

export function createArchiveInbox(api: InboxesApiPort): ArchiveInbox {
  return (id) => api.archive(id);
}

function withoutEmpty(values: Record<string, string>): Record<string, string> {
  return Object.fromEntries(Object.entries(values).filter(([, v]) => v.trim() !== ''));
}

export function createListEmailOAuthProviders(api: InboxesApiPort): ListEmailOAuthProviders {
  return () => api.listEmailOAuthProviders();
}

/** The URL of the sign-in at the provider (spec 0044); the browser goes there next. */
export function createStartEmailOAuth(api: InboxesApiPort): StartEmailOAuth {
  return (provider, inboxId) => api.startEmailOAuth(provider, inboxId);
}
