// What the SLA screens work with (spec 0034). Plain data and rules: no framework, no HTTP.

/** The three targets of a policy (spec 0034 §15 P1). */
export type TargetKind = 'first_response' | 'next_response' | 'resolution';
export const TARGET_KINDS: readonly TargetKind[] = ['first_response', 'next_response', 'resolution'];

/** Seconds of each target; null when the policy has no such target. */
export interface Targets {
  firstResponse: number | null;
  nextResponse: number | null;
  resolution: number | null;
}

export interface Policy {
  id: string;
  name: string;
  description: string;
  targets: Targets;
  /** Count only the business hours of the conversation's inbox. */
  businessHours: boolean;
  version: number;
  archivedAt: Date | null;
}

export interface PolicyFields {
  name: string;
  description: string;
  targets: Targets;
  businessHours: boolean;
}

/** Limits the backend enforces (§5.2); the form checks them first to save a round trip. */
export const MIN_TARGET = 60;
export const MAX_TARGET = 30 * 24 * 3600;
export const MAX_NAME = 80;
export const MAX_DESCRIPTION = 500;

export type Unit = 'minutes' | 'hours';

/** The value and unit a form shows for seconds: hours when they divide evenly, minutes otherwise. */
export function toUnits(seconds: number): { value: number; unit: Unit } {
  return seconds % 3600 === 0
    ? { value: seconds / 3600, unit: 'hours' }
    : { value: Math.round(seconds / 60), unit: 'minutes' };
}

/** Seconds of a value in a unit; null for an empty or invalid value. */
export function fromUnits(value: string, unit: Unit): number | null {
  const n = Number(value.trim().replace(',', '.'));
  if (value.trim() === '' || !Number.isFinite(n) || n <= 0) return null;
  return Math.round(n * (unit === 'hours' ? 3600 : 60));
}

export type FieldProblem = 'required' | 'invalid';

/** The problems of a policy's fields, keyed by the backend's field names. */
export function checkPolicy(f: PolicyFields): Record<string, FieldProblem> {
  const out: Record<string, FieldProblem> = {};
  const name = f.name.trim();
  if (name === '') out.name = 'required';
  else if ([...name].length > MAX_NAME) out.name = 'invalid';
  if ([...f.description.trim()].length > MAX_DESCRIPTION) out.description = 'invalid';
  const entries: [string, number | null][] = [
    ['first_response_seconds', f.targets.firstResponse],
    ['next_response_seconds', f.targets.nextResponse],
    ['resolution_seconds', f.targets.resolution],
  ];
  for (const [field, v] of entries) {
    if (v !== null && (v < MIN_TARGET || v > MAX_TARGET)) out[field] = 'invalid';
  }
  if (entries.every(([, v]) => v === null)) out.targets = 'required';
  return out;
}

/** Where a target of a running SLA stands. */
export type TargetStatus = 'running' | 'paused' | 'hit' | 'missed';

export interface RunningTarget {
  status: TargetStatus | null;
  dueAt: Date | null;
}

/** The SLA a conversation runs now (§9). */
export interface RunningSla {
  policyId: string;
  policyName: string;
  startedAt: Date;
  firstResponse: RunningTarget;
  nextResponse: RunningTarget;
  resolution: RunningTarget;
}

export function targetOf(s: RunningSla, k: TargetKind): RunningTarget {
  return k === 'first_response' ? s.firstResponse : k === 'next_response' ? s.nextResponse : s.resolution;
}

/** A report row: one missed target (§9). */
export interface Miss {
  kind: TargetKind;
  missedAt: Date;
  dueAt: Date;
  conversationId: string;
  conversationNumber: number;
  policyId: string;
  policyName: string;
  contactName: string;
}

export interface SlaReport {
  /** Finished cycles in the range, and how many of them hit every target. */
  cycles: number;
  hit: number;
  missed: number;
  /** Conversations with an SLA in the range. */
  conversations: number;
  /** Missed targets in the range; items holds the latest of them. */
  misses: number;
  items: Miss[];
}

/** Share of finished cycles that hit every target, 0..1; null without finished cycles (§5.8). */
export function hitRate(r: SlaReport): number | null {
  return r.cycles === 0 ? null : r.hit / r.cycles;
}

/** Days of a report, as YYYY-MM-DD in the company's time zone. */
export interface DayRange {
  from: string;
  to: string;
}

export interface ReportFilters {
  policyId?: string;
  inboxId?: string;
  teamId?: string;
  agentId?: string;
}

/** A CSV cell: quoted when needed, and never read as a formula by a spreadsheet. */
export function csvCell(value: string | number | null): string {
  if (value === null) return '';
  let s = String(value);
  if (/^[=+\-@\t\r]/.test(s)) s = `'${s}`;
  return /[",\n\r]/.test(s) ? `"${s.replaceAll('"', '""')}"` : s;
}

/** Lines of a CSV file: a header and rows, CRLF-ended. */
export function toCSV(header: (string | number | null)[], rows: (string | number | null)[][]): string {
  return `${[header, ...rows].map((r) => r.map(csvCell).join(',')).join('\r\n')}\r\n`;
}
