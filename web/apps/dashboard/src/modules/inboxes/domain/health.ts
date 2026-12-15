// Health of an inbox's connection (spec 0023). Reasons and provider details are fixed codes and
// bounded values: never a token, a raw error or another URL.

import type { WebhookRegistration } from './inbox';

export type HealthState = 'unknown' | 'ok' | 'warning' | 'problem';

export const HEALTH_STATES: readonly HealthState[] = ['unknown', 'ok', 'warning', 'problem'];

export type HealthReasonCode =
  | 'credentials_invalid'
  | 'webhook_moved'
  | 'phone_restricted'
  | 'receipts_failing'
  | 'token_expiring'
  | 'delivery_errors'
  | 'quality_low'
  | 'silent'
  | 'receipts_backlog'
  | 'check_failing';

export const HEALTH_REASONS: readonly HealthReasonCode[] = [
  'credentials_invalid',
  'webhook_moved',
  'phone_restricted',
  'receipts_failing',
  'token_expiring',
  'delivery_errors',
  'quality_low',
  'silent',
  'receipts_backlog',
  'check_failing',
];

export interface HealthReason {
  code: HealthReasonCode;
  since: Date;
}

export interface ConnectionHealth {
  state: HealthState;
  /** false for a disconnected inbox, which is not checked. */
  active: boolean;
  /** A check is running now. */
  checking: boolean;
  reasons: HealthReason[];
  checkedAt: Date | null;
  nextCheckAt: Date | null;
  /** What the provider said of the account, from a fixed list of keys. */
  provider: Record<string, string>;
  receipts: { failed: number; stalePending: number; lastReceivedAt: Date | null };
  /** null when the silence alert is off. */
  silenceAlertHours: number | null;
  /** Until when the previous webhook URL keeps working after a change. */
  previousTokenValidUntil: Date | null;
}

export interface WebhookRotation {
  webhookUrl: string;
  /** For channels with a verify token (WhatsApp): it changes too and is pasted with the URL. */
  verifyToken: string | null;
  previousValidUntil: Date;
  /** For channels whose webhook omni registers itself (Telegram). */
  registration: WebhookRegistration | null;
}

/** 1 to 168 hours turns the silence alert on; 0 turns it off. */
export const MAX_SILENCE_HOURS = 168;
