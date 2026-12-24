import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  DeliveryPendingError,
  ForbiddenError,
  LimitReachedError,
  NotFoundError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import {
  type Delivery,
  type DeliveryStatus,
  WEBHOOK_EVENTS,
  type Webhook,
  type WebhookEvent,
  type WebhookInput,
} from '../domain/webhooks';
import type { OutgoingWebhooksApiPort } from '../ports/webhooks-api-port';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The settings page is lazy: customFetch with the contract's paths keeps this out of the
// initial load (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number | null => (typeof v === 'number' ? v : null);
const date = (v: unknown): Date | null => (typeof v === 'string' && v ? new Date(v) : null);

function toError(res: Res): Error {
  const code = isRec(res.data) ? res.data.code : undefined;
  if (code === 'validation_failed') {
    const errs = isRec(res.data) && Array.isArray(res.data.errors) ? res.data.errors : [];
    return new ValidationError(errs.filter(isRec).map((e) => ({ field: str(e.field), code: str(e.code) })));
  }
  if (code === 'limit_reached') return new LimitReachedError();
  if (code === 'version_conflict') return new VersionConflictError();
  if (code === 'delivery_pending') return new DeliveryPendingError();
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new ForbiddenError();
  if (res.status === 404) return new NotFoundError();
  return new ApiError(res.status);
}

const STATUSES: readonly DeliveryStatus[] = ['pending', 'delivered', 'failed'];

export function toDelivery(d: unknown): Delivery {
  const r = isRec(d) ? d : {};
  return {
    id: str(r.id),
    event: str(r.event),
    status: STATUSES.includes(r.status as DeliveryStatus) ? (r.status as DeliveryStatus) : 'pending',
    attempts: num(r.attempts) ?? 0,
    code: num(r.last_status_code),
    durationMs: num(r.last_duration_ms),
    error: typeof r.last_error === 'string' ? r.last_error : null,
    nextAttemptAt: date(r.next_attempt_at),
    createdAt: date(r.created_at) ?? new Date(0),
    deliveredAt: date(r.delivered_at),
    body: str(r.body),
  };
}

export function toWebhook(d: unknown): Webhook {
  const r = isRec(d) ? d : {};
  const events = Array.isArray(r.events)
    ? r.events.filter((e): e is WebhookEvent => WEBHOOK_EVENTS.includes(e as WebhookEvent))
    : [];
  return {
    id: str(r.id),
    name: str(r.name),
    url: str(r.url),
    events,
    inboxIds: Array.isArray(r.inbox_ids) ? r.inbox_ids.map(str) : [],
    status: r.status === 'paused' ? 'paused' : 'active',
    pausedAt: date(r.paused_at),
    rotatedUntil: date(r.rotated_until),
    version: num(r.version) ?? 1,
    last: isRec(r.last_delivery) ? toDelivery(r.last_delivery) : null,
  };
}

const body = (w: WebhookInput) => ({ name: w.name.trim(), url: w.url.trim(), events: w.events, inbox_ids: w.inboxIds });

function withSecret(res: Res) {
  const d = isRec(res.data) ? res.data : {};
  return { webhook: toWebhook(d.webhook), secret: str(d.secret) };
}

export class HttpOutgoingWebhooksApiAdapter implements OutgoingWebhooksApiPort {
  async list() {
    const res = await call('/api/v1/webhooks', 'GET');
    if (res.status !== 200) throw toError(res);
    const items = isRec(res.data) && Array.isArray(res.data.items) ? res.data.items : [];
    return items.map(toWebhook);
  }

  async create(w: WebhookInput) {
    const res = await call('/api/v1/webhooks', 'POST', body(w));
    if (res.status !== 201) throw toError(res);
    return withSecret(res);
  }

  async update(id: string, version: number, w: WebhookInput) {
    const res = await call(`/api/v1/webhooks/${id}`, 'PUT', { ...body(w), version });
    if (res.status !== 200) throw toError(res);
    return toWebhook(res.data);
  }

  async remove(id: string) {
    const res = await call(`/api/v1/webhooks/${id}`, 'DELETE');
    if (res.status !== 204) throw toError(res);
  }

  async rotate(id: string, version: number) {
    const res = await call(`/api/v1/webhooks/${id}/rotate-secret`, 'POST', { version });
    if (res.status !== 200) throw toError(res);
    return withSecret(res);
  }

  async resume(id: string) {
    const res = await call(`/api/v1/webhooks/${id}/resume`, 'POST');
    if (res.status !== 200) throw toError(res);
    return toWebhook(res.data);
  }

  async test(id: string) {
    const res = await call(`/api/v1/webhooks/${id}/test`, 'POST');
    if (res.status !== 200) throw toError(res);
    return toDelivery(res.data);
  }

  async deliveries(id: string, cursor?: string) {
    const q = cursor ? `?cursor=${encodeURIComponent(cursor)}` : '';
    const res = await call(`/api/v1/webhooks/${id}/deliveries${q}`, 'GET');
    if (res.status !== 200) throw toError(res);
    const d = isRec(res.data) ? res.data : {};
    const items = Array.isArray(d.items) ? d.items.map(toDelivery) : [];
    return { items, next: typeof d.next_cursor === 'string' ? d.next_cursor : null };
  }

  async redeliver(id: string, delivery: string) {
    const res = await call(`/api/v1/webhooks/${id}/deliveries/${delivery}/redeliver`, 'POST');
    if (res.status !== 200) throw toError(res);
    return toDelivery(res.data);
  }
}
