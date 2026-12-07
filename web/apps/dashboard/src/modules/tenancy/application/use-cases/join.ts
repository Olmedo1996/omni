import { InvalidInvitationError } from '../../domain/errors';
import type { InvitationPreview, NewAccount, SetupInput } from '../../domain/member';
import type { ActiveTenant } from '../../domain/tenant';
import type { InvitationTokenStore, SessionPort } from '../../ports/session-port';
import type { TenancyApiPort } from '../../ports/tenancy-api-port';

export interface InvitationView {
  preview: InvitationPreview;
  hasSession: boolean;
}

export type OpenInvitation = (token: string | undefined) => Promise<InvitationView>;
export type AcceptInvitation = () => Promise<ActiveTenant>;
export type AcceptInvitationNew = (account: NewAccount) => Promise<void>;
export type ForgetInvitation = () => void;
export type LogoutForInvitation = () => Promise<void>;
export type GetSetupStatus = () => Promise<{ available: boolean }>;
export type RunSetup = (input: SetupInput) => Promise<void>;

/** Runs fn with the stored token; an invalid token is forgotten. */
async function withToken<T>(store: InvitationTokenStore, fn: (token: string) => Promise<T>): Promise<T> {
  const token = store.get();
  if (!token) throw new InvalidInvitationError();
  try {
    return await fn(token);
  } catch (err) {
    if (err instanceof InvalidInvitationError) store.clear();
    throw err;
  }
}

/**
 * Opens the invitation page (spec 0004 §4): a token from the link is kept in the tab's storage,
 * never in another URL, so it survives going to the login and back.
 */
export function createOpenInvitation(
  api: TenancyApiPort,
  session: SessionPort,
  store: InvitationTokenStore,
): OpenInvitation {
  return async (token) => {
    if (token) store.set(token);
    const [preview, hasSession] = await Promise.all([
      withToken(store, (t) => api.previewInvitation(t)),
      session.hasSession(),
    ]);
    return { preview, hasSession };
  };
}

/** Accepts with the current session; the company becomes active. */
export function createAcceptInvitation(api: TenancyApiPort, store: InvitationTokenStore): AcceptInvitation {
  return async () => {
    const active = await withToken(store, (t) => api.acceptInvitation(t));
    store.clear();
    return active;
  };
}

/** Accepts creating the account (or claiming an unconfirmed one); the person logs in next. */
export function createAcceptInvitationNew(api: TenancyApiPort, store: InvitationTokenStore): AcceptInvitationNew {
  return async (account) => {
    await withToken(store, (t) => api.acceptInvitationNew(t, { ...account, displayName: account.displayName.trim() }));
    store.clear();
  };
}

export function createForgetInvitation(store: InvitationTokenStore): ForgetInvitation {
  return () => store.clear();
}

/** The invitation is for another email: close the session, keeping the token. */
export function createLogoutForInvitation(session: SessionPort): LogoutForInvitation {
  return () => session.logout();
}

export function createGetSetupStatus(api: TenancyApiPort): GetSetupStatus {
  return () => api.getSetupStatus();
}

export function createRunSetup(api: TenancyApiPort): RunSetup {
  return (input) =>
    api.runSetup({ ...input, code: input.code.trim(), email: input.email.trim(), tenantName: input.tenantName.trim() });
}
