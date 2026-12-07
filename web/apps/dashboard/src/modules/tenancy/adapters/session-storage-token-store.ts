import type { InvitationTokenStore } from '../ports/session-port';

const KEY = 'omni.invite_token';

/**
 * Keeps the invitation token in the tab's sessionStorage (spec 0004 plan §7): it survives the
 * trip to the login without ever being part of a URL, and goes away with the tab.
 */
export class SessionStorageTokenStore implements InvitationTokenStore {
  get(): string | null {
    try {
      return sessionStorage.getItem(KEY);
    } catch {
      return null;
    }
  }

  set(token: string): void {
    try {
      sessionStorage.setItem(KEY, token);
    } catch {
      // Storage disabled: the token lives only in this page.
    }
  }

  clear(): void {
    try {
      sessionStorage.removeItem(KEY);
    } catch {
      // nothing to clear
    }
  }
}
