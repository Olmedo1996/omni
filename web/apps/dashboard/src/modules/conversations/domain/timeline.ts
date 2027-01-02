import type { Message } from './conversation';

/** What happened to a conversation (spec 0011), as the thread shows it between the messages (spec 0039). */
export type ActivityKind =
  | 'created'
  | 'reopened'
  | 'resolved'
  | 'claimed'
  | 'assigned'
  | 'transferred'
  | 'unassigned'
  | 'team_changed'
  | 'macro_applied'
  | 'auto_assigned'
  | 'returned_to_queue'
  | 'snoozed'
  | 'automation_applied'
  | 'attributes_changed'
  | 'csat_sent'
  | 'csat_not_sent'
  | 'csat_received'
  // The AI assistant (spec 0048).
  | 'assistant_started'
  | 'assistant_handoff'
  | 'assistant_stopped'
  // The customer's tone raised the priority (spec 0058).
  | 'tone_priority_raised'
  // A conversation flow attended it (spec 0063).
  | 'flow_started'
  | 'flow_ended'
  // An action the AI assistant could not take (spec 0064).
  | 'assistant_action'
  // An order of the conversation was sent, paid or cancelled (spec 0067); fields hold its number.
  | 'order_sent'
  | 'order_paid'
  | 'order_cancelled'
  | 'order_expired'
  | 'call_started'
  | 'call_ended'
  | 'call_permission';

export const ACTIVITY_KINDS: readonly ActivityKind[] = [
  'created',
  'reopened',
  'resolved',
  'claimed',
  'assigned',
  'transferred',
  'unassigned',
  'team_changed',
  'macro_applied',
  'auto_assigned',
  'returned_to_queue',
  'snoozed',
  'automation_applied',
  'attributes_changed',
  'csat_sent',
  'csat_not_sent',
  'csat_received',
  'assistant_started',
  'assistant_handoff',
  'assistant_stopped',
  'tone_priority_raised',
  'flow_started',
  'flow_ended',
  'assistant_action',
  'order_sent',
  'order_paid',
  'order_cancelled',
  'order_expired',
  'call_started',
  'call_ended',
  'call_permission',
];

/** Why the AI assistant handed a conversation over or stopped (spec 0048). */
export const ASSISTANT_REASONS = [
  'no_answer',
  'asked_human',
  'reply_limit',
  'ai_unavailable',
  'window_closed',
  'no_text',
  'agent_replied',
  'stopped',
  'team',
] as const;
export type AssistantReason = (typeof ASSISTANT_REASONS)[number];

/** Why a conversation flow stopped attending a conversation (spec 0063). */
export const FLOW_END_REASONS = [
  'completed',
  'handoff',
  'assistant',
  'no_answer',
  'failed',
  'loop',
  'agent_replied',
  'assigned',
  'closed',
  'stopped',
] as const;
export type FlowEndReason = (typeof FLOW_END_REASONS)[number];

export type ActivityActor = 'contact' | 'user' | 'system' | 'automation' | 'assistant';

export interface Activity {
  id: string;
  kind: ActivityKind;
  at: Date;
  actorType: ActivityActor;
  actorId: string | null;
  /** For an automation, the name of the rule when it acted; for the assistant, its name. */
  actorLabel: string | null;
  /** Who it went to, the new team or the macro, depending on the kind. */
  targetId: string | null;
  /** Why it went back to the queue, or why a survey was not sent (spec 0042). */
  reason:
    | 'owner_unavailable'
    | 'access_lost'
    | 'window_closed'
    | 'undeliverable'
    | AssistantReason
    | FlowEndReason
    | null;
  /** For csat_received, the rating from 1 to 5 (spec 0042). */
  rating: number | null;
  /** The custom attributes that changed (their keys, never the values). */
  fields: string[];
}

/** A day separator, a message (the first of its group or not) or an activity line. */
export type TimelineItem =
  | { kind: 'day'; key: string; day: Date }
  | { kind: 'message'; m: Message; first: boolean }
  | { kind: 'activity'; a: Activity };

/** Messages of one author closer than this go in one group (spec 0039 §9). */
export const GROUP_WINDOW_MS = 5 * 60_000;

/** The calendar day of a moment where the person is, as YYYY-MM-DD. */
export type DayOf = (d: Date) => string;

/** Who wrote a message, for grouping: the contact, one person, one rule or the system; a note is apart. */
function author(m: Message): string {
  return `${m.kind}:${m.senderType}:${m.senderId ?? m.senderLabel ?? ''}`;
}

/**
 * The thread as it shows (spec 0039): the messages in their order, each activity before the
 * first message that came after it, a separator when the day changes, and each message marked
 * as the first of its group when the author, the day or a gap of more than five minutes starts a
 * new one. An activity older than the oldest message loaded waits until that page is loaded, so
 * it never shows above messages it happened after.
 */
export function buildTimeline(
  messages: readonly Message[],
  activity: readonly Activity[],
  hasOlder: boolean,
  dayOf: DayOf,
): TimelineItem[] {
  const oldest = messages[0]?.createdAt.getTime() ?? 0;
  const pending = activity
    .filter((a) => !hasOlder || a.at.getTime() >= oldest)
    .sort((a, b) => a.at.getTime() - b.at.getTime());
  const out: TimelineItem[] = [];
  let day = '';
  let prev: Message | null = null;
  const separate = (at: Date) => {
    const d = dayOf(at);
    if (d === day) return;
    day = d;
    prev = null;
    out.push({ kind: 'day', key: `day-${d}`, day: at });
  };
  const addActivity = (a: Activity) => {
    separate(a.at);
    prev = null;
    out.push({ kind: 'activity', a });
  };
  let i = 0;
  for (const m of messages) {
    while (i < pending.length && (pending[i] as Activity).at.getTime() < m.createdAt.getTime()) {
      addActivity(pending[i] as Activity);
      i++;
    }
    separate(m.createdAt);
    const last: Message | null = prev;
    const first =
      last === null ||
      author(last) !== author(m) ||
      Math.abs(m.createdAt.getTime() - last.createdAt.getTime()) > GROUP_WINDOW_MS;
    out.push({ kind: 'message', m, first });
    prev = m;
  }
  for (; i < pending.length; i++) addActivity(pending[i] as Activity);
  return out;
}

/** "today", "yesterday" or "date": how a separator names its day, from the day of now. */
export function dayName(day: string, today: string, yesterday: string): 'today' | 'yesterday' | 'date' {
  if (day === today) return 'today';
  if (day === yesterday) return 'yesterday';
  return 'date';
}
