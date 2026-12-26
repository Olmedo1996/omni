// Reminders of a person about a conversation (spec 0052). Pure types and rules, no I/O.

export type ReminderStatus = 'pending' | 'due' | 'done' | 'cancelled';
export const LIST_STATUSES = ['pending', 'due', 'done'] as const;
export type ListStatus = (typeof LIST_STATUSES)[number];

export const NOTE_MAX = 500;
/** A reminder rings between 5 minutes and a year from now (§5.1). */
export const MIN_AHEAD_MS = 5 * 60_000;
export const MAX_AHEAD_MS = 365 * 86_400_000;

export interface Reminder {
  id: string;
  conversationId: string;
  userId: string;
  createdBy: string | null;
  dueAt: Date;
  note: string;
  onlyIfNoReply: boolean;
  status: ReminderStatus;
  notifiedAt: Date | null;
  doneAt: Date | null;
}

export interface ReminderItem {
  reminder: Reminder;
  conversation: { id: string; number: number; contactId: string; inboxId: string };
}

export interface ReminderPage {
  items: ReminderItem[];
  nextCursor: string | null;
}

export interface NewReminder {
  dueAt: Date;
  note: string;
  userId: string | null;
  onlyIfNoReply: boolean;
  clientId: string;
}

export interface ReminderChange {
  dueAt?: Date;
  note?: string;
  status?: 'pending' | 'done';
}

export type DueProblem = 'too_soon' | 'too_late' | null;

/** Whether a reminder may ring at due, checked before the round trip. */
export function dueProblem(due: Date, now: Date): DueProblem {
  const ahead = due.getTime() - now.getTime();
  if (ahead < MIN_AHEAD_MS - 1000) return 'too_soon';
  if (ahead > MAX_AHEAD_MS) return 'too_late';
  return null;
}

/** Open ones first by time, then due ones, then the rest newest first (the panel's order). */
export function sortForPanel(list: readonly Reminder[]): Reminder[] {
  const rank = (r: Reminder) => (r.status === 'pending' ? 0 : r.status === 'due' ? 1 : 2);
  return [...list].sort((a, b) => rank(a) - rank(b) || a.dueAt.getTime() - b.dueAt.getTime());
}
