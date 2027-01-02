import type { TFunction } from 'i18next';

import { CALL_REASONS, formatDuration } from '@/modules/calls';

import { type Activity, FLOW_END_REASONS, type FlowEndReason } from '../../domain/timeline';

/** The names an activity line needs: the company's people and teams by id, and who reads. */
export interface ActivityNames {
  people?: ReadonlyMap<string, string>;
  teams?: ReadonlyMap<string, string>;
  me?: string | null;
}

function person(id: string | null, names: ActivityNames, fallback: string, me: string): string {
  if (id !== null && id === names.me) return me;
  return (id !== null ? names.people?.get(id) : undefined) || fallback;
}

function callEnded(t: TFunction, a: Activity, names: ActivityNames): string {
  const [status, reason, seconds, acceptedBy, direction] = a.fields;
  if (direction === 'outbound') return outboundEnded(t, a, names);
  if (status === 'completed') {
    const duration = formatDuration(Number(seconds) || 0);
    if (acceptedBy && acceptedBy === names.me) return t('calls.thread.completed_you', { duration });
    const who = person(acceptedBy ?? null, names, t('conversations.activity.someone'), t('conversations.activity.you'));
    return t('calls.thread.completed', { actor: who, duration });
  }
  if (status === 'failed') return t('calls.thread.failed');
  if (status === 'missed' || status === 'rejected' || status === 'no_answer') {
    const known = CALL_REASONS.find((r) => r === reason) ?? 'nobody_answered';
    return t('calls.thread.missed', { reason: t(`calls.reasons.${known}`) });
  }
  return t('calls.thread.ended');
}

/** The end of a call the business started (spec 0069 §9): its actor is who called. */
function outboundEnded(t: TFunction, a: Activity, names: ActivityNames): string {
  const [status, reason, seconds] = a.fields;
  switch (status) {
    case 'completed': {
      const duration = formatDuration(Number(seconds) || 0);
      if (a.actorId && a.actorId === names.me) return t('calls.thread.outbound_completed_you', { duration });
      const who = person(a.actorId, names, t('conversations.activity.someone'), t('conversations.activity.you'));
      return t('calls.thread.outbound_completed', { actor: who, duration });
    }
    case 'rejected':
      return t('calls.thread.rejected');
    case 'no_answer':
      return t(reason === 'cancelled' ? 'calls.thread.cancelled' : 'calls.thread.no_answer');
    case 'failed':
      return t('calls.thread.failed');
    default:
      return t('calls.thread.ended');
  }
}

/** The customer's permission to be called (spec 0069 §9): asked, allowed until a date, or refused. */
function callPermission(t: TFunction, a: Activity, names: ActivityNames, who: string): string {
  const [what, until, permanent] = a.fields;
  if (what === 'requested') {
    return a.actorId && a.actorId === names.me
      ? t('calls.thread.permission_requested_you')
      : t('calls.thread.permission_requested', { actor: who });
  }
  if (what === 'accepted') {
    const end = until ? new Date(until) : null;
    if (permanent === 'permanent' || !end || Number.isNaN(end.getTime()))
      return t('calls.thread.permission_accepted_permanent');
    const date = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'long' }).format(end);
    return t('calls.thread.permission_accepted', { date });
  }
  return t('calls.thread.permission_rejected');
}

/** Who did it, as the line names them. */
function actor(t: TFunction, a: Activity, names: ActivityNames): string {
  switch (a.actorType) {
    case 'contact':
      return t('conversations.activity.contact');
    case 'system':
      return t('conversations.activity.system');
    case 'automation':
      // Spec 0082: the inbox's automatic close, no rule.
      if (a.actorLabel === 'auto_resolve') return t('conversations.activity.autoResolve');
      return a.actorLabel
        ? t('conversations.activity.rule', { name: a.actorLabel })
        : t('conversations.activity.anyRule');
    case 'assistant':
      return a.actorLabel ?? t('ai.thread.assistant');
    default:
      return person(a.actorId, names, t('conversations.activity.someone'), t('conversations.activity.you'));
  }
}

const HANDOFF_REASONS = [
  'no_answer',
  'asked_human',
  'reply_limit',
  'ai_unavailable',
  'window_closed',
  'no_text',
  'action_failed',
  'team',
] as const;

function handoffReason(r: Activity['reason']): (typeof HANDOFF_REASONS)[number] {
  return HANDOFF_REASONS.find((h) => h === r) ?? 'no_answer';
}

function flowEndReason(r: Activity['reason']): FlowEndReason {
  return FLOW_END_REASONS.find((x) => x === r) ?? 'stopped';
}

const EXTERNAL_OUTCOMES = ['done', 'confirmed', 'failed', 'unconfirmed'] as const;

const ACTION_KINDS = [
  'add_tags',
  'set_priority',
  'set_attributes',
  'label',
  'priority',
  'contact',
  'attribute',
] as const;

const PRIORITY_NAMES = ['none', 'low', 'medium', 'high', 'urgent'] as const;

function tonePriority(p: string | undefined): (typeof PRIORITY_NAMES)[number] {
  return PRIORITY_NAMES.find((x) => x === p) ?? 'none';
}

/**
 * One line of the thread for something that happened to the conversation (spec 0039 §9). It
 * names people and teams and the attributes that changed, never values or message content.
 */
export function activityText(t: TFunction, a: Activity, names: ActivityNames): string {
  const who = actor(t, a, names);
  // "Tomaste la conversación", not "Tú tomó": what the reader did has its own sentence.
  const context = a.actorType === 'user' && a.actorId !== null && a.actorId === names.me ? 'you' : undefined;
  // "a ti": who reads is named as the object of the sentence.
  const target = person(a.targetId, names, t('conversations.activity.unknownPerson'), t('conversations.actions.me'));
  switch (a.kind) {
    case 'team_changed':
      return a.targetId === null
        ? t('conversations.activity.team_removed', { actor: who, context })
        : t('conversations.activity.team_changed', {
            actor: who,
            context,
            target: names.teams?.get(a.targetId) || t('conversations.activity.unknownTeam'),
          });
    case 'returned_to_queue':
      if (a.reason === 'owner_unavailable') return t('conversations.activity.returned_owner_unavailable', { target });
      if (a.reason === 'access_lost') return t('conversations.activity.returned_access_lost', { target });
      return t('conversations.activity.returned_to_queue');
    // Satisfaction surveys (spec 0042): their texts load with the inbox, like the rest of the lazy ones.
    case 'csat_sent':
      return t('csat.thread.sent');
    case 'csat_not_sent':
      return a.reason === 'window_closed'
        ? t('csat.thread.notSent.window_closed')
        : t('csat.thread.notSent.undeliverable');
    case 'csat_received':
      return t('csat.thread.received', { rating: a.rating ?? '?' });
    // The AI assistant (spec 0048): its texts load with the inbox, like the rest of the AI ones.
    case 'assistant_started':
      return t('ai.thread.started', { actor: who });
    case 'assistant_handoff':
      return t(`ai.thread.handoff.${handoffReason(a.reason)}`);
    // Spec 0064: the fields hold the kind of action and what it named.
    case 'assistant_action': {
      // An external action (PR3): the reason says how the call went.
      if (a.fields[0] === 'external') {
        const outcome = EXTERNAL_OUTCOMES.find((o) => o === a.reason) ?? 'failed';
        return t(`ai.thread.external.${outcome}`, { name: a.fields[1] ?? '' });
      }
      const kind = ACTION_KINDS.find((k) => k === a.fields[0]) ?? 'other';
      const name = a.fields[1] ? ` «${a.fields[1]}»` : '';
      return t('ai.thread.refused', { kind: t(`ai.thread.actionKinds.${kind}`), name });
    }
    case 'assistant_stopped':
      return a.reason === 'agent_replied'
        ? t('ai.thread.stoppedReplied', { actor: who })
        : t('ai.thread.stopped', { actor: who, context });
    // Spec 0067: the fields hold the order's number; its texts load with the inbox.
    case 'order_sent':
    case 'order_paid':
    case 'order_cancelled':
      // Part 2: Mercado Pago or Stripe confirmed the payment, nobody marked it.
      if (a.kind === 'order_paid' && a.actorType === 'system')
        return t('catalog.thread.order_paid_system', { number: a.fields[0] ?? '?' });
      return t(context === 'you' ? `catalog.thread.${a.kind}_you` : `catalog.thread.${a.kind}`, {
        actor: who,
        number: a.fields[0] ?? '?',
      });
    // Spec 0078: the link's time was over; nobody did it.
    case 'order_expired':
      return t('catalog.thread.order_expired', { number: a.fields[0] ?? '?' });
    // Spec 0069: a WhatsApp call; call_started holds its direction, call_ended its status,
    // reason, seconds, who answered and direction, call_permission the customer's permission.
    case 'call_started':
      if (a.fields[0] === 'outbound') {
        return context === 'you' ? t('calls.thread.outbound_you') : t('calls.thread.outbound', { actor: who });
      }
      return t('calls.thread.started');
    case 'call_ended':
      return callEnded(t, a, names);
    case 'call_permission':
      return callPermission(t, a, names, who);
    // Spec 0063: a flow attended the conversation; flow_started carries its name.
    case 'flow_started':
      return t('flows.activity.started', { name: a.fields[0] ?? '' });
    case 'flow_ended':
      return t(`flows.activity.ended.${flowEndReason(a.reason)}`, { actor: who });
    // Spec 0058: the fields hold the priority before and after.
    case 'tone_priority_raised':
      return t('ai.tone.raised', {
        from: t(`ai.tone.priorities.${tonePriority(a.fields[0])}`),
        to: t(`ai.tone.priorities.${tonePriority(a.fields[1])}`),
      });
    case 'attributes_changed':
      return t('conversations.activity.attributes_changed', {
        actor: who,
        context,
        fields: a.fields.length > 0 ? a.fields.join(', ') : t('conversations.activity.attributes'),
      });
    default:
      return t(`conversations.activity.${a.kind}`, { actor: who, target, context });
  }
}
