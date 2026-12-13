// Webhook diagnostics of an inbox (spec 0017). Receipts never carry the event content.

export type ReceiptStatus = 'pending' | 'processed' | 'discarded' | 'failed';
export type WebhookHealth = 'waiting' | 'failing' | 'backlog' | 'healthy';

export interface WebhookReceipt {
  id: string;
  kind: 'message' | 'status' | 'echo' | 'reaction';
  status: ReceiptStatus;
  outcome: string | null;
  providerEventId: string;
  receivedAt: Date;
  processedAt: Date | null;
  replayCount: number;
}

export interface WebhookSummary {
  pending: number;
  processed: number;
  discarded: number;
  failed: number;
  lastReceivedAt: Date | null;
}

export interface WebhookDiagnostics {
  health: WebhookHealth;
  summary: WebhookSummary;
  items: WebhookReceipt[];
  nextCursor: string | null;
}
