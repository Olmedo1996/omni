import type { ListStatus, NewReminder, Reminder, ReminderChange, ReminderPage } from '../domain/reminder';

/**
 * What the reminder screens need from the backend (spec 0052 §7). Failures reject with
 * domain/errors.ts, UnauthenticatedError on a 401 and ApiError otherwise.
 */
export interface RemindersApiPort {
  ofConversation(conversationId: string): Promise<Reminder[]>;
  create(conversationId: string, r: NewReminder): Promise<Reminder>;
  update(id: string, change: ReminderChange): Promise<Reminder>;
  remove(id: string): Promise<void>;
  mine(status: ListStatus, cursor: string | null): Promise<ReminderPage>;
}
