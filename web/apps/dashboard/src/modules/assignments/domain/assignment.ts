// Automatic assignment (spec 0027): the person's availability and the queue of an inbox.

export const AVAILABILITY = ['online', 'busy', 'offline'] as const;
/** online receives while connected; busy keeps its conversations and receives no new ones. */
export type Availability = (typeof AVAILABILITY)[number];

export const WAITING_REASONS = [
  'nobody_online',
  'all_at_limit',
  'team_disabled',
  'too_old',
  'only_previous_owner',
] as const;
/** Why a conversation without an owner was not handed out. */
export type WaitingReason = (typeof WAITING_REASONS)[number];

export const isAvailability = (v: unknown): v is Availability => AVAILABILITY.some((a) => a === v);
export const isWaitingReason = (v: unknown): v is WaitingReason => WAITING_REASONS.some((r) => r === v);

export interface QueueConversation {
  id: string;
  number: number;
  contactId: string;
  teamId: string | null;
  priority: string;
  waitingSince: Date | null;
  waitingReason: WaitingReason | null;
}

export interface QueueMember {
  userId: string;
  /** Whether the person receives conversations of this inbox automatically. */
  autoAssign: boolean;
  status: Availability;
  /** Has the app open now (seen in the last 90 seconds). */
  connected: boolean;
  /** Open or pending conversations the person owns in the company. */
  active: number;
  /** The same, in this inbox: what the limit counts. */
  activeInInbox: number;
}

export interface AssignmentQueue {
  autoAssign: boolean;
  /** null = no limit per person. */
  maxPerAgent: number | null;
  /** Open conversations of the inbox without an owner. */
  waiting: number;
  /** The first 100 waiting conversations, in the order they are handed out. */
  items: QueueConversation[];
  members: QueueMember[];
}
