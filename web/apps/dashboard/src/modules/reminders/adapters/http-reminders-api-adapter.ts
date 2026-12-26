import {
  createReminder,
  deleteReminder,
  listConversationReminders,
  listMyReminders,
  updateReminder,
} from '@omni/api-client';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  type FieldError,
  ReminderLimitError,
  ReminderNotFoundError,
  ReminderPersonError,
  ReminderValidationError,
} from '../domain/errors';
import type { ListStatus, NewReminder, Reminder, ReminderChange, ReminderItem, ReminderPage } from '../domain/reminder';
import type { RemindersApiPort } from '../ports/reminders-api-port';

interface Res {
  status: number;
  data: unknown;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const num = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);
const bad = (res: Res) => new ApiError(res.status);
const STATUSES = ['pending', 'due', 'done', 'cancelled'];

function ensure(res: Res, ok: number): void {
  if (res.status === ok) return;
  if (res.status === 401) throw new UnauthenticatedError();
  if (res.status === 404) throw new ReminderNotFoundError();
  const d = isRec(res.data) ? res.data : {};
  if (d.code === 'reminder_limit') throw new ReminderLimitError();
  if (d.code === 'reminder_person') throw new ReminderPersonError();
  if (d.code === 'validation_failed') {
    const errors = Array.isArray(d.errors) ? d.errors : [];
    const fields: FieldError[] = errors
      .filter((e): e is Rec => isRec(e) && str(e.field) && str(e.code))
      .map((e) => ({ field: e.field as string, code: e.code as string }));
    throw new ReminderValidationError(fields);
  }
  throw new ApiError(res.status);
}

const date = (v: unknown) => (str(v) ? new Date(v) : null);

function toReminder(res: Res, r: unknown): Reminder {
  if (
    !isRec(r) ||
    !str(r.id) ||
    !str(r.conversation_id) ||
    !str(r.user_id) ||
    !str(r.due_at) ||
    !str(r.status) ||
    !STATUSES.includes(r.status)
  ) {
    throw bad(res);
  }
  return {
    id: r.id,
    conversationId: r.conversation_id,
    userId: r.user_id,
    createdBy: str(r.created_by) ? r.created_by : null,
    dueAt: new Date(r.due_at),
    note: str(r.note) ? r.note : '',
    onlyIfNoReply: r.only_if_no_reply === true,
    status: r.status as Reminder['status'],
    notifiedAt: date(r.notified_at),
    doneAt: date(r.done_at),
  };
}

function toItem(res: Res, i: unknown): ReminderItem {
  if (!isRec(i) || !isRec(i.conversation)) throw bad(res);
  const c = i.conversation;
  if (!str(c.id) || !num(c.number) || !str(c.contact_id) || !str(c.inbox_id)) throw bad(res);
  return {
    reminder: toReminder(res, i.reminder),
    conversation: { id: c.id, number: c.number, contactId: c.contact_id, inboxId: c.inbox_id },
  };
}

/** Implements the port with the client generated from the OpenAPI contract (ADR-0017). */
export class HttpRemindersApiAdapter implements RemindersApiPort {
  async ofConversation(conversationId: string): Promise<Reminder[]> {
    const res = await listConversationReminders(conversationId);
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return (d.items as unknown[]).map((r) => toReminder(res, r));
  }

  async create(conversationId: string, r: NewReminder): Promise<Reminder> {
    const res = await createReminder(conversationId, {
      due_at: r.dueAt.toISOString(),
      note: r.note,
      only_if_no_reply: r.onlyIfNoReply,
      client_id: r.clientId,
      ...(r.userId ? { user_id: r.userId } : {}),
    });
    ensure(res, 201);
    return toReminder(res, res.data);
  }

  async update(id: string, change: ReminderChange): Promise<Reminder> {
    const res = await updateReminder(id, {
      ...(change.dueAt ? { due_at: change.dueAt.toISOString() } : {}),
      ...(change.note !== undefined ? { note: change.note } : {}),
      ...(change.status ? { status: change.status } : {}),
    });
    ensure(res, 200);
    return toReminder(res, res.data);
  }

  async remove(id: string): Promise<void> {
    ensure(await deleteReminder(id), 204);
  }

  async mine(status: ListStatus, cursor: string | null): Promise<ReminderPage> {
    const res = await listMyReminders({ status, ...(cursor ? { cursor } : {}) });
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return {
      items: (d.items as unknown[]).map((i) => toItem(res, i)),
      nextCursor: str(d.next_cursor) ? d.next_cursor : null,
    };
  }
}
