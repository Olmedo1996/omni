import {
  countUnreadNotifications,
  getNotificationPreferences,
  getPushConfig,
  listNotifications,
  markAllNotificationsRead,
  markNotificationRead,
  markNotificationUnread,
  putNotificationPreferences,
  subscribePush,
  unsubscribePush,
} from '@omni/api-client';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import { NoticeNotFoundError, PushEndpointRejectedError, PushNotConfiguredError } from '../domain/errors';
import {
  isReason,
  isSoundMode,
  type Media,
  type Notice,
  type NoticePage,
  type Preferences,
  REASONS,
} from '../domain/notification';
import type { BrowserSubscription, NotificationsApiPort } from '../ports/notifications-api-port';

/** What every generated function resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const num = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);
const bad = (res: Res) => new ApiError(res.status);

function code(res: Res): string | undefined {
  return isRec(res.data) && str(res.data.code) ? res.data.code : undefined;
}

function ensureStatus(res: Res, ok: number): void {
  if (res.status === ok) return;
  if (res.status === 401) throw new UnauthenticatedError();
  if (res.status === 404) throw new NoticeNotFoundError();
  if (code(res) === 'push_not_configured') throw new PushNotConfiguredError();
  if (code(res) === 'invalid_push_endpoint') throw new PushEndpointRejectedError();
  throw new ApiError(res.status);
}

function toNotice(res: Res, n: unknown): Notice {
  if (
    !isRec(n) ||
    !str(n.id) ||
    !str(n.conversation_id) ||
    !num(n.conversation_number) ||
    !str(n.inbox_id) ||
    !str(n.contact_id) ||
    !isReason(n.reason) ||
    !num(n.count) ||
    !str(n.last_activity_at) ||
    !isRec(n.actor)
  ) {
    throw bad(res);
  }
  const type = n.actor.type === 'user' || n.actor.type === 'contact' ? n.actor.type : 'system';
  return {
    id: n.id,
    conversationId: n.conversation_id,
    conversationNumber: n.conversation_number,
    inboxId: n.inbox_id,
    contactId: n.contact_id,
    reason: n.reason,
    count: n.count,
    read: n.read === true,
    actor: { type, id: str(n.actor.id) ? n.actor.id : null },
    lastActivityAt: new Date(n.last_activity_at),
  };
}

function toMedia(res: Res, m: unknown): Media {
  if (!isRec(m)) throw bad(res);
  return { inApp: m.in_app === true, email: m.email === true, push: m.push === true };
}

function toPreferences(res: Res): Preferences {
  const d = res.data;
  if (!isRec(d) || !isRec(d.types) || !isRec(d.sound) || !isSoundMode(d.sound.mode)) throw bad(res);
  const types = d.types;
  return {
    types: Object.fromEntries(REASONS.map((r) => [r, toMedia(res, types[r])])) as Preferences['types'],
    sound: { mode: d.sound.mode, always: d.sound.always === true },
  };
}

const fromMedia = (m: Media) => ({ in_app: m.inApp, email: m.email, push: m.push });

/** Implements the port with the client generated from the OpenAPI contract (ADR-0017). */
export class HttpNotificationsApiAdapter implements NotificationsApiPort {
  async list(status: 'unread' | 'all', cursor: string | null): Promise<NoticePage> {
    const res = await listNotifications({ status, ...(cursor ? { cursor } : {}) });
    ensureStatus(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return {
      items: (d.items as unknown[]).map((n) => toNotice(res, n)),
      nextCursor: str(d.next_cursor) ? d.next_cursor : null,
    };
  }

  async countUnread(): Promise<number> {
    const res = await countUnreadNotifications();
    ensureStatus(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !num(d.count)) throw bad(res);
    return d.count;
  }

  async markRead(id: string): Promise<void> {
    ensureStatus(await markNotificationRead(id), 204);
  }

  async markUnread(id: string): Promise<void> {
    ensureStatus(await markNotificationUnread(id), 204);
  }

  async markAllRead(): Promise<void> {
    ensureStatus(await markAllNotificationsRead(), 204);
  }

  async getPreferences(): Promise<Preferences> {
    const res = await getNotificationPreferences();
    ensureStatus(res, 200);
    return toPreferences(res);
  }

  async putPreferences(p: Preferences): Promise<Preferences> {
    const res = await putNotificationPreferences({
      types: {
        assigned: fromMedia(p.types.assigned),
        new_message: fromMedia(p.types.new_message),
        new_conversation: fromMedia(p.types.new_conversation),
        mention: fromMedia(p.types.mention),
        sla_missed: fromMedia(p.types.sla_missed),
        reminder: fromMedia(p.types.reminder),
        order_paid: fromMedia(p.types.order_paid),
      },
      sound: { mode: p.sound.mode, always: p.sound.always },
    });
    ensureStatus(res, 200);
    return toPreferences(res);
  }

  async getPushKey(): Promise<string | null> {
    const res = await getPushConfig();
    ensureStatus(res, 200);
    const d = res.data as unknown;
    return isRec(d) && str(d.public_key) && d.public_key !== '' ? d.public_key : null;
  }

  async subscribe(s: BrowserSubscription): Promise<void> {
    ensureStatus(await subscribePush({ endpoint: s.endpoint, keys: { p256dh: s.p256dh, auth: s.auth } }), 204);
  }

  async unsubscribe(endpoint: string): Promise<void> {
    ensureStatus(await unsubscribePush({ endpoint }), 204);
  }
}
