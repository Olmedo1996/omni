import type { EmailOAuthProvider } from '../domain/email';
import type { Inbox, InboxChanges, InboxMember, NewInbox, Provider, Reconnection } from '../domain/inbox';

/**
 * What the inboxes use cases need from the backend, one method per endpoint (spec 0008 §7).
 * Failures reject with the errors of domain/errors.ts; a 401 rejects with UnauthenticatedError.
 */
export interface InboxesApiPort {
  listProviders(): Promise<Provider[]>;
  listInboxes(includeArchived: boolean): Promise<Inbox[]>;
  getInbox(id: string): Promise<Inbox>;
  createInbox(input: NewInbox): Promise<Inbox>;
  updateInbox(id: string, changes: InboxChanges, version: number): Promise<Inbox>;
  listMembers(id: string): Promise<InboxMember[]>;
  addMembers(id: string, userIds: string[]): Promise<InboxMember[]>;
  removeMember(id: string, userId: string): Promise<void>;
  /** Whether the member receives conversations by themselves (spec 0027); returns every member. */
  updateMember(id: string, userId: string, autoAssign: boolean): Promise<InboxMember[]>;
  disconnect(id: string): Promise<void>;
  reconnect(id: string, input: Reconnection): Promise<Inbox>;
  /** New secrets for the same account of an active inbox; the webhook URL stays (spec 0020). */
  replaceCredentials(id: string, credentials: Record<string, string>): Promise<Inbox>;
  /** Registers the webhook URL at the provider again (spec 0021); the result is on the connection. */
  registerWebhook(id: string): Promise<Inbox>;
  archive(id: string): Promise<void>;
  /** The providers the installation offers to connect a mailbox with (spec 0044). */
  listEmailOAuthProviders(): Promise<EmailOAuthProvider[]>;
  /** Starts the sign-in at the provider, for a new mailbox or to reconnect inboxId; the URL to go to. */
  startEmailOAuth(provider: EmailOAuthProvider, inboxId?: string): Promise<string>;
}
