/** Spec 0083: a reply written now that omni sends later, as the person who wrote it. */

export type ScheduledStatus = 'pending' | 'sent' | 'skipped' | 'failed' | 'cancelled';

export interface ScheduledMessage {
  id: string;
  authorId: string;
  body: string;
  format: 'text' | 'markdown';
  sendAt: Date;
  cancelOnReply: boolean;
  status: ScheduledStatus;
  /** Why it was skipped or failed: contact_replied, conversation_resolved, reply_window_closed… */
  reason: string | null;
  version: number;
}

export interface ScheduleToSend {
  body: string;
  format?: 'markdown';
  sendAt: Date;
  cancelOnReply: boolean;
  clientId: string;
}

export interface ScheduleChange {
  body: string;
  format?: 'markdown';
  sendAt: Date;
  cancelOnReply: boolean;
  version: number;
}

/** The reasons with a text of their own; any other one reads as a generic failure. */
export const SCHEDULED_REASONS = [
  'contact_replied',
  'conversation_resolved',
  'reply_window_closed',
  'contact_not_writable',
  'not_assignee',
  'not_connected',
  'credentials_invalid',
  'author_gone',
  'author_no_access',
] as const;

export const MIN_AHEAD_MS = 60_000;
export const MAX_AHEAD_MS = 180 * 24 * 60 * 60_000;
/** The conversation takes at most this many waiting. */
export const MAX_PENDING = 10;

/** Whether a time can be chosen now: from 1 minute to 180 days ahead. */
export function validSendAt(at: Date, now: Date): boolean {
  const ms = at.getTime() - now.getTime();
  return Number.isFinite(ms) && ms >= MIN_AHEAD_MS && ms <= MAX_AHEAD_MS;
}
