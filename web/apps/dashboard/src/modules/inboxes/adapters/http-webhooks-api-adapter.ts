import { listWebhookReceipts, replayWebhookReceipt } from '@omni/api-client';

import { ApiError } from '@/shared/http/api-error';

import type { ReceiptStatus, WebhookDiagnostics, WebhookHealth, WebhookReceipt } from '../domain/webhooks';
import type { WebhooksApiPort } from '../ports/webhooks-api-port';
import { toError } from './http-inboxes-api-adapter';

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);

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
}
