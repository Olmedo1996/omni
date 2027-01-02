// Outgoing webhooks (spec 0043, part 2). Pure: no I/O.

export const WEBHOOK_EVENTS = [
  'conversation.created',
  'conversation.status_changed',
  'conversation.assigned',
  'message.created',
  'contact.created',
  'contact.updated',
  'csat.received',
  'order.sent',
  'order.paid',
  'order.cancelled',
  'order.expired',
  'deal.created',
  'deal.updated',
  'deal.stage_changed',
  'deal.won',
  'deal.lost',
  'deal.reopened',
  'deal.deleted',
] as const;
export type WebhookEvent = (typeof WEBHOOK_EVENTS)[number];

export type DeliveryStatus = 'pending' | 'delivered' | 'failed';

export interface Delivery {
  id: string;
  event: string;
  status: DeliveryStatus;
  attempts: number;
  code: number | null;
  durationMs: number | null;
  error: string | null;
  nextAttemptAt: Date | null;
  createdAt: Date;
  deliveredAt: Date | null;
  body: string;
}

export interface Webhook {
  id: string;
  name: string;
  url: string;
  events: WebhookEvent[];
  inboxIds: string[];
  status: 'active' | 'paused';
  pausedAt: Date | null;
  rotatedUntil: Date | null;
  version: number;
  last: Delivery | null;
}

export interface WebhookInput {
  name: string;
  url: string;
  events: WebhookEvent[];
  inboxIds: string[];
}

export const MAX_WEBHOOK_NAME = 80;

export type WebhookProblem = 'name_required' | 'name_too_long' | 'url_invalid' | 'events_required';

/** The problems of a form the backend would refuse, by field. */
export function webhookProblems(in_: WebhookInput): Partial<Record<'name' | 'url' | 'events', WebhookProblem>> {
  const out: Partial<Record<'name' | 'url' | 'events', WebhookProblem>> = {};
  const name = in_.name.trim();
  if (!name) out.name = 'name_required';
  else if ([...name].length > MAX_WEBHOOK_NAME) out.name = 'name_too_long';
  const url = in_.url.trim();
  let ok = false;
  try {
    const u = new URL(url);
    ok = (u.protocol === 'https:' || u.protocol === 'http:') && u.hostname !== '' && !u.username && !u.password;
  } catch {
    ok = false;
  }
  if (!ok) out.url = 'url_invalid';
  if (in_.events.length === 0) out.events = 'events_required';
  return out;
}

/** Pretty-prints a delivery body for reading; a body that is not JSON stays as it is. */
export function prettyBody(body: string): string {
  try {
    return JSON.stringify(JSON.parse(body), null, 2);
  } catch {
    return body;
  }
}
