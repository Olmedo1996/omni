import {
  checkInboxHealth,
  getInboxHealth,
  listWebhookReceipts,
  replayWebhookReceipt,
  rotateInboxWebhookToken,
} from '@omni/api-client';

import { ApiError } from '@/shared/http/api-error';

import {
  type ConnectionHealth,
  HEALTH_REASONS,
  HEALTH_STATES,
  type HealthReason,
  type WebhookRotation,
} from '../domain/health';
import type { ReceiptStatus, WebhookDiagnostics, WebhookHealth, WebhookReceipt } from '../domain/webhooks';
import type { WebhooksApiPort } from '../ports/webhooks-api-port';
import { toError, toRegistration } from './http-inboxes-api-adapter';

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const date = (v: unknown): Date | null => (str(v) ? new Date(v) : null);

const STATUSES: readonly ReceiptStatus[] = ['pending', 'processed', 'discarded', 'failed'];
const HEALTH: readonly WebhookHealth[] = ['waiting', 'failing', 'backlog', 'healthy'];
const KINDS: readonly WebhookReceipt['kind'][] = ['message', 'status', 'echo', 'reaction'];

function toReceipt(status: number, r: unknown): WebhookReceipt {
  if (!isRec(r) || !str(r.id) || !str(r.provider_event_id) || !str(r.received_at)) throw new ApiError(status);
  const kind = KINDS.find((k) => k === r.kind);
  const st = STATUSES.find((s) => s === r.status);
  if (!kind || !st) throw new ApiError(status);
  return {
    id: r.id,
    kind,
    status: st,
    outcome: str(r.outcome) ? r.outcome : null,
    providerEventId: r.provider_event_id,
    receivedAt: new Date(r.received_at),
    processedAt: str(r.processed_at) ? new Date(r.processed_at) : null,
    replayCount: num(r.replay_count),
  };
}

function toReasons(v: unknown): HealthReason[] {
  if (!Array.isArray(v)) return [];
  // A reason this screen does not know yet is left out rather than shown as a raw code.
  return v.flatMap((r: unknown) => {
    if (!isRec(r) || !str(r.since)) return [];
    const code = HEALTH_REASONS.find((c) => c === r.code);
    return code ? [{ code, since: new Date(r.since) }] : [];
  });
}

function toProvider(v: unknown): Record<string, string> {
  if (!isRec(v)) return {};
  return Object.fromEntries(Object.entries(v).filter((e): e is [string, string] => str(e[1])));
}

/** Implements the port with the generated client (ADR-0017). */
export class HttpWebhooksApiAdapter implements WebhooksApiPort {
  async diagnostics(inboxId: string, query: { status?: ReceiptStatus; cursor?: string }): Promise<WebhookDiagnostics> {
    const res = await listWebhookReceipts(inboxId, query);
    if (res.status !== 200) throw toError(res);
    const d: unknown = res.data;
    const health = isRec(d) ? HEALTH.find((h) => h === d.health) : undefined;
    if (!isRec(d) || !health || !isRec(d.summary) || !Array.isArray(d.items)) throw new ApiError(res.status);
    const s = d.summary;
    return {
      health,
      summary: {
        pending: num(s.pending),
        processed: num(s.processed),
        discarded: num(s.discarded),
        failed: num(s.failed),
        lastReceivedAt: str(s.last_received_at) ? new Date(s.last_received_at) : null,
      },
      items: (d.items as unknown[]).map((r) => toReceipt(res.status, r)),
      nextCursor: str(d.next_cursor) ? d.next_cursor : null,
    };
  }

  async replay(inboxId: string, receiptId: string): Promise<void> {
    const res = await replayWebhookReceipt(inboxId, receiptId);
    if (res.status !== 202) throw toError(res);
  }

  async health(inboxId: string): Promise<ConnectionHealth> {
    const res = await getInboxHealth(inboxId);
    if (res.status !== 200) throw toError(res);
    const d: unknown = res.data;
    const state = isRec(d) ? HEALTH_STATES.find((h) => h === d.state) : undefined;
    if (!isRec(d) || !state || !isRec(d.receipts)) throw new ApiError(res.status);
    const r = d.receipts;
    return {
      state,
      active: d.active === true,
      checking: d.checking === true,
      reasons: toReasons(d.reasons),
      checkedAt: date(d.checked_at),
      nextCheckAt: date(d.next_check_at),
      provider: toProvider(d.provider),
      receipts: { failed: num(r.failed), stalePending: num(r.stale_pending), lastReceivedAt: date(r.last_received_at) },
      silenceAlertHours: typeof d.silence_alert_hours === 'number' ? d.silence_alert_hours : null,
      previousTokenValidUntil: date(d.previous_token_valid_until),
    };
  }

  async checkNow(inboxId: string): Promise<void> {
    const res = await checkInboxHealth(inboxId);
    if (res.status !== 202) throw toError(res);
  }

  async rotateWebhookToken(inboxId: string): Promise<WebhookRotation> {
    const res = await rotateInboxWebhookToken(inboxId);
    if (res.status !== 200) throw toError(res);
    const d: unknown = res.data;
    if (!isRec(d) || !str(d.webhook_url) || !str(d.previous_valid_until)) throw new ApiError(res.status);
    return {
      webhookUrl: d.webhook_url,
      verifyToken: str(d.verify_token) ? d.verify_token : null,
      previousValidUntil: new Date(d.previous_valid_until),
      registration: toRegistration(d.webhook_registration),
    };
  }
}
