import type { Session } from '../../domain/session';
import type { IdentityApiPort } from '../../ports/identity-api-port';

export type ListSessions = () => Promise<Session[]>;
export type RevokeSession = (id: string) => Promise<void>;
export type RevokeOtherSessions = () => Promise<void>;

/** Active sessions, this browser's first, then the most recently used. */
export function createListSessions(api: IdentityApiPort): ListSessions {
  return async () =>
    (await api.listSessions()).sort(
      (a, b) => Number(b.current) - Number(a.current) || b.lastSeenAt.getTime() - a.lastSeenAt.getTime(),
    );
}

/** Closes one session. Closing the current one is a logout. */
export function createRevokeSession(api: IdentityApiPort): RevokeSession {
  return (id) => api.revokeSession(id);
}

export function createRevokeOtherSessions(api: IdentityApiPort): RevokeOtherSessions {
  return () => api.revokeOtherSessions();
}
