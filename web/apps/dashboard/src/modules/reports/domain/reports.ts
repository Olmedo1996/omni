// The rules of the reports screen (spec 0033): metrics, ranges of days, grouping and the
// export to CSV. Pure: no React, no HTTP.

export const METRICS = [
  'conversations_created',
  'conversations_resolved',
  'conversations_reopened',
  'messages_received',
  'messages_sent',
  'first_response_time',
  'resolution_time',
  'customer_waiting_time',
] as const;
export type MetricName = (typeof METRICS)[number];

/** Metrics that are times: shown as a duration, where less is better. */
export const TIME_METRICS: readonly MetricName[] = ['first_response_time', 'resolution_time', 'customer_waiting_time'];
export const isTime = (m: MetricName) => TIME_METRICS.includes(m);

export type CountedBy = 'created' | 'resolved' | 'reopened' | 'message' | 'replied';

export interface Card {
  metric: MetricName;
  countedBy: CountedBy;
  count: number;
  /** Seconds, null without facts (times only). */
  average: number | null;
  median: number | null;
}

export interface DayRange {
  from: string;
  to: string;
}

export interface Summary {
  range: DayRange;
  previousRange: DayRange;
  timeZone: string;
  updatedAt: string | null;
  current: Card[];
  previous: Card[];
}

export const GROUPS = ['day', 'week', 'month'] as const;
export type Group = (typeof GROUPS)[number];

export interface Point {
  start: string;
  count: number;
  average: number | null;
}

export interface Series {
  metric: MetricName;
  group: Group;
  points: Point[];
}

export interface Row {
  id: string;
  name: string;
  gone: boolean;
  cards: Card[];
}

export interface Table {
  range: DayRange;
  timeZone: string;
  rows: Row[];
}

export interface Live {
  open: number;
  unattended: number;
  unassigned: number;
  pending: number;
  snoozed: number;
}

export type Presence = 'online' | 'busy' | 'offline';

export interface LiveAgent {
  userId: string;
  name: string;
  presence: Presence;
  open: number;
  unattended: number;
}

export interface LiveTeam {
  id: string;
  name: string;
  open: number;
  unattended: number;
  unassigned: number;
}

export type Dimension = 'agents' | 'teams' | 'inboxes';

/** At most one of each; more than one reads the facts on the server. */
export interface Filters {
  agentId?: string;
  teamId?: string;
  inboxId?: string;
  business: boolean;
}

export const PRESETS = ['7', '30', '90', '365'] as const;
export type Preset = (typeof PRESETS)[number];

/** Today's date (YYYY-MM-DD) in a time zone; UTC when the zone is unknown. */
export function todayIn(timeZone: string, now: Date = new Date()): string {
  const fmt = (tz: string) =>
    new Intl.DateTimeFormat('en-CA', { timeZone: tz, year: 'numeric', month: '2-digit', day: '2-digit' }).format(now);
  try {
    return fmt(timeZone);
  } catch {
    return fmt('UTC');
  }
}

function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** The last n days up to today, both included. */
export function presetRange(preset: Preset, today: string): DayRange {
  return { from: addDays(today, -(Number(preset) - 1)), to: today };
}

/** The groupings a range of n days allows (§5.4): day up to 92, week from 14, month from 60. */
export function groupsFor(days: number): Group[] {
  return GROUPS.filter((g) => (g === 'day' ? days <= 92 : g === 'week' ? days >= 14 : days >= 60));
}

export function defaultGroup(days: number): Group {
  return days <= 92 ? 'day' : 'week';
}

/** A card by metric. */
export function cardOf(cards: Card[], metric: MetricName): Card | undefined {
  return cards.find((c) => c.metric === metric);
}

/** The value a card shows: the count, or the average seconds of a time. */
export function metricValue(card: Card | undefined): number | null {
  if (!card) return null;
  return isTime(card.metric) ? card.average : card.count;
}

/**
 * The change against the previous range, as a fraction (0.2 = +20 %), and whether it is good:
 * fewer seconds is better for a time, more resolved is better for a count of resolutions.
 * Null when either side has no value or the previous is 0.
 */
export function changeOf(now: Card | undefined, before: Card | undefined): { ratio: number; good: boolean } | null {
  const a = metricValue(now);
  const b = metricValue(before);
  if (a === null || b === null || b === 0 || now === undefined) return null;
  const ratio = (a - b) / b;
  if (ratio === 0) return { ratio, good: true };
  const lowerIsBetter = isTime(now.metric) || now.metric === 'conversations_reopened';
  return { ratio, good: lowerIsBetter ? ratio < 0 : ratio > 0 };
}

/** Parts of a duration in seconds, for a short text ("2 h 5 min", "45 s"). */
export function durationParts(seconds: number): { days: number; hours: number; minutes: number; seconds: number } {
  const s = Math.max(0, Math.round(seconds));
  return {
    days: Math.floor(s / 86_400),
    hours: Math.floor((s % 86_400) / 3600),
    minutes: Math.floor((s % 3600) / 60),
    seconds: s % 60,
  };
}

/** A spreadsheet reads a cell that starts with these as a formula (§7). */
export function csvCell(value: string | number | null): string {
  if (value === null) return '';
  let s = String(value);
  if (/^[=+\-@\t\r]/.test(s)) s = `'${s}`;
  return /[",\n\r]/.test(s) ? `"${s.replaceAll('"', '""')}"` : s;
}

/** Lines of a CSV file: a header and rows, separated by commas, CRLF-ended. */
export function toCSV(header: (string | number | null)[], rows: (string | number | null)[][]): string {
  return [header, ...rows].map((r) => r.map(csvCell).join(',')).join('\r\n') + '\r\n';
}

/** The groups of the tone report (spec 0076), in their order; urgent is any reading with urgency. */
export const TONE_GROUPS = ['urgent', 'negative', 'neutral', 'positive', 'unread'] as const;
export type ToneGroupName = (typeof TONE_GROUPS)[number];

/** The customer tone of the conversations created in a range, as the AI last read it. */
export interface ToneReport {
  range: DayRange;
  timeZone: string;
  conversations: number;
  groups: { tone: ToneGroupName; conversations: number; resolved: number; replySeconds: number | null }[];
  priorityRaises: number;
}

/** Why the AI assistant handed a conversation to the people (spec 0048). */
export const ASSISTANT_REASONS = [
  'no_answer',
  'asked_human',
  'reply_limit',
  'ai_unavailable',
  'window_closed',
  'no_text',
] as const;
export type AssistantReason = (typeof ASSISTANT_REASONS)[number];

/** What the AI assistant did in a range: the attentions that started in it and how they ended. */
export interface AssistantReport {
  range: DayRange;
  timeZone: string;
  attended: number;
  handedOff: number;
  /** From the most frequent; their sum is handedOff. */
  reasons: { reason: AssistantReason; count: number }[];
  /** A person answered or stopped it. */
  takenOver: number;
  /** Still attended, or ended by a resolution, a snooze or an assignment. */
  withoutHandoff: number;
}

/** The share of the attentions, 0 to 100 and rounded; null without attentions. */
export function shareOf(part: number, total: number): number | null {
  return total > 0 ? Math.round((part / total) * 100) : null;
}
