import type { NoticePage, Preferences } from '../domain/notification';

export interface BrowserSubscription {
  endpoint: string;
  p256dh: string;
  auth: string;
}

/**
 * What the notice screens need from the backend (spec 0030 §7). Failures reject with
 * domain/errors.ts, UnauthenticatedError on a 401 and ApiError otherwise.
 */
export interface NotificationsApiPort {
  list(status: 'unread' | 'all', cursor: string | null): Promise<NoticePage>;
  countUnread(): Promise<number>;
  markRead(id: string): Promise<void>;
  markUnread(id: string): Promise<void>;
  markAllRead(): Promise<void>;
  getPreferences(): Promise<Preferences>;
  putPreferences(p: Preferences): Promise<Preferences>;
  /** The VAPID public key, or null when the server sends no pushes. */
  getPushKey(): Promise<string | null>;
  subscribe(s: BrowserSubscription): Promise<void>;
  unsubscribe(endpoint: string): Promise<void>;
}
