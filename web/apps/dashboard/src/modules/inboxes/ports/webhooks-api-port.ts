import type { ConnectionHealth, WebhookRotation } from '../domain/health';
import type { ReceiptStatus, WebhookDiagnostics } from '../domain/webhooks';

/**
 * What the diagnostics and health screens need from the backend (specs 0017 §4 and 0023 §8).
 * Errors as in domain/errors.ts.
 */
export interface WebhooksApiPort {
  diagnostics(inboxId: string, query: { status?: ReceiptStatus; cursor?: string }): Promise<WebhookDiagnostics>;
  replay(inboxId: string, receiptId: string): Promise<void>;
  health(inboxId: string): Promise<ConnectionHealth>;
  /** Queues a check with the provider; the result arrives in health(). */
  checkNow(inboxId: string): Promise<void>;
  /** A new webhook URL; the previous one keeps working for a while. */
  rotateWebhookToken(inboxId: string): Promise<WebhookRotation>;
}
