// WhatsApp calls in the panel (spec 0069): what a call is, its states and why one was missed.

export const CALL_STATUSES = [
  'ringing',
  'in_progress',
  'completed',
  'missed',
  'rejected',
  'failed',
  'no_answer',
] as const;
export type CallStatus = (typeof CALL_STATUSES)[number];

export const CALL_REASONS = [
  'nobody_answered',
  'nobody_available',
  'rejected',
  'outside_hours',
  'calls_off',
  'customer_rejected',
  'agent_lost',
  'provider_failed',
  'cancelled',
] as const;
export type CallReason = (typeof CALL_REASONS)[number];

export type CallDirection = 'inbound' | 'outbound';

export interface Call {
  id: string;
  inboxId: string;
  inboxName: string;
  conversationId: string;
  conversationNumber: number;
  contactId: string;
  contactName: string;
  direction: CallDirection;
  status: CallStatus;
  reason: CallReason | null;
  acceptedBy: string | null;
  /** Who called the customer, for a call the business started (spec 0069 §9). */
  startedBy: string | null;
  /** It still rings for the person who asked. */
  ringsForMe: boolean;
  ringingAt: Date;
  answeredAt: Date | null;
  endedAt: Date | null;
  durationSeconds: number | null;
  /** The customer's offer, only while it rings for the person who asked. */
  sdpOffer: string | null;
  /** For a call the person started, the customer's answer once their phone took it. */
  sdpAnswer: string | null;
  /** Its inbox recorded calls when it was answered: the browser of who is in it records it. */
  record: boolean;
  /** How its recording stands (spec 0069 part 3); null before the first part. */
  recording: RecordingState | null;
}

export const RECORDING_STATES = ['recording', 'finishing', 'done', 'empty', 'failed'] as const;
export type RecordingState = (typeof RECORDING_STATES)[number];

/** The formats omni keeps a recording in, as the browser's recorder names them. */
export const RECORDING_TYPES = ['audio/webm', 'audio/ogg'] as const;
export type RecordingType = (typeof RECORDING_TYPES)[number];

/** omni takes the recording in parts of up to 1 MB. */
export const RECORDING_PART_MAX = 1 << 20;

/** The customer's permission to be called from a conversation's inbox (spec 0069 §9). */
export type PermissionStatus = 'none' | 'requested' | 'temporary' | 'permanent' | 'rejected';

export interface CallPermission {
  /** Whether the inbox takes calls at all. */
  enabled: boolean;
  status: PermissionStatus;
  expiresAt: Date | null;
  requestedAt: Date | null;
  /** omni and WhatsApp let the agent ask once a day. */
  canRequest: boolean;
  canCall: boolean;
}

export const PERMISSION_TEXT_MAX = 500;

export interface CallPage {
  items: Call[];
  nextCursor: string | null;
}

export interface CallFilter {
  direction?: CallDirection;
  statuses?: CallStatus[];
  inboxId?: string;
  conversationId?: string;
}

/** The call settings of a WhatsApp inbox. Version 0: never saved. */
export interface InboxCallSettings {
  enabled: boolean;
  missedMessage: string;
  useInboxHours: boolean;
  callbackPermission: boolean;
  permissionText: string;
  record: boolean;
  transcribe: boolean;
  version: number;
}

export const MISSED_MESSAGE_MAX = 1000;

/** The calls that ring for the person now, oldest first. */
export function ringingForMe(calls: readonly Call[]): Call[] {
  return calls
    .filter((c) => c.status === 'ringing' && c.ringsForMe && c.sdpOffer)
    .sort((a, b) => a.ringingAt.getTime() - b.ringingAt.getTime());
}

/** The call the person is making that still rings at the customer's phone, if any. */
export function myOutgoing(calls: readonly Call[], userId: string | undefined): Call | undefined {
  if (!userId) return undefined;
  return calls.find((c) => c.direction === 'outbound' && c.status === 'ringing' && c.startedBy === userId);
}

/** The call the person is in, if any. */
export function myCall(calls: readonly Call[], userId: string | undefined): Call | undefined {
  if (!userId) return undefined;
  return calls.find((c) => c.status === 'in_progress' && c.acceptedBy === userId);
}

/** 0:07, 12:30, 1:02:03. */
export function formatDuration(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const ss = String(s % 60).padStart(2, '0');
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

/** Seconds since the call was answered, at now. */
export function elapsed(call: Pick<Call, 'answeredAt'>, now: Date): number {
  return call.answeredAt ? Math.max(0, Math.floor((now.getTime() - call.answeredAt.getTime()) / 1000)) : 0;
}

/** A missed call, by the person's eye: it rang and nobody talked. */
export function isMissed(c: Pick<Call, 'status'>): boolean {
  return c.status === 'missed' || c.status === 'no_answer' || c.status === 'rejected';
}
