// Pure view state of the current user (no React, no fetch). Tested without rendering.

import type { User } from '../../domain/user';

export type MeState =
  | { kind: 'loading' }
  | { kind: 'ok'; displayName: string; email: string }
  | { kind: 'unauthenticated' }
  | { kind: 'error' };

/** What the query reports, reduced to what the state needs. */
export interface MeQuerySnapshot {
  status: 'pending' | 'error' | 'success';
  isFetching: boolean;
  /** Result of the use case: the user, or null without a session. */
  user?: User | null;
}

export function toMeState(q: MeQuerySnapshot): MeState {
  if (q.status === 'pending') return { kind: 'loading' };
  if (q.status === 'success') {
    if (q.user) return { kind: 'ok', displayName: q.user.displayName, email: q.user.email };
    return { kind: 'unauthenticated' };
  }
  // Network failure, 5xx or an unexpected body. A retry in progress shows loading again.
  return q.isFetching ? { kind: 'loading' } : { kind: 'error' };
}
