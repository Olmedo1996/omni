import type { ReceiptStatus, WebhookDiagnostics } from '../domain/webhooks';

/** What the diagnostics screen needs from the backend (spec 0017 §4). Errors as in domain/errors.ts. */
export interface WebhooksApiPort {
  diagnostics(inboxId: string, query: { status?: ReceiptStatus; cursor?: string }): Promise<WebhookDiagnostics>;
  replay(inboxId: string, receiptId: string): Promise<void>;
}
