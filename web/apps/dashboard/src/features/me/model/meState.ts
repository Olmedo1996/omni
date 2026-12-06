// Pure view state of the current user (no React, no fetch).

export type MeState =
  | { kind: 'loading' }
  | { kind: 'ok'; displayName: string; email: string }
  | { kind: 'unauthenticated' }
  | { kind: 'error' };

/** What the query reports, reduced to what the state needs. */
export interface MeQuerySnapshot {
  status: 'pending' | 'error' | 'success';
  isFetching: boolean;
  /** HTTP response when the request completed: the generated client resolves 4xx/5xx too. */
  response?: { status: number; data: unknown };
}

function isMe(data: unknown): data is { display_name: string; email: string } {
  if (typeof data !== 'object' || data === null) return false;
  const d = data as Record<string, unknown>;
  return typeof d.display_name === 'string' && typeof d.email === 'string';
}

export function toMeState(q: MeQuerySnapshot): MeState {
  if (q.status === 'pending') return { kind: 'loading' };
  if (q.status === 'success' && q.response) {
    const { status, data } = q.response;
    if (status === 200 && isMe(data)) return { kind: 'ok', displayName: data.display_name, email: data.email };
    if (status === 401) return { kind: 'unauthenticated' };
  }
  // Network failure, 5xx or an unexpected body. A retry in progress shows loading again.
  return q.isFetching ? { kind: 'loading' } : { kind: 'error' };
}
