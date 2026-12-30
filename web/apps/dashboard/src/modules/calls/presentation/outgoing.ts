// The call the person is starting from a conversation (spec 0069 §9). The «Llamar» button
// opens the microphone and makes the offer; the call window takes the session over once omni
// recorded the call, and keeps it until the call ends. They share it here because they are
// mounted apart.

import type { CallSession } from './webrtc';

let current: { callId: string; session: CallSession } | null = null;
const listeners = new Set<() => void>();

export const outgoing = {
  get: () => current,
  /** The button hands over the session of the call omni recorded. */
  set(callId: string, session: CallSession) {
    current?.session.close();
    current = { callId, session };
    for (const l of listeners) l();
  },
  /** The window took it: it is no longer waiting here. */
  take(callId: string): CallSession | null {
    if (current?.callId !== callId) return null;
    const s = current.session;
    current = null;
    for (const l of listeners) l();
    return s;
  },
  subscribe(l: () => void) {
    listeners.add(l);
    return () => listeners.delete(l);
  },
};
