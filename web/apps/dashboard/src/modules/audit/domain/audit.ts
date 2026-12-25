/** One field of the target before and after; a secret one has only `changed` (spec 0050). */
export interface AuditChange {
  old?: unknown;
  new?: unknown;
  changed?: boolean;
}

export type ActorType = 'user' | 'api_key' | 'rule' | 'assistant' | 'system';

/** One entry of the company audit log. */
export interface AuditEntry {
  id: string;
  at: Date;
  actorType: ActorType;
  actorId: string | null;
  actorLabel: string;
  action: string;
  targetType: string;
  targetId: string | null;
  targetLabel: string;
  changes: Record<string, AuditChange>;
  ip: string | null;
  userAgent: string;
}

export interface AuditPage {
  items: AuditEntry[];
  nextCursor: string | null;
}

/** The filters of the log; empty ones do not filter. */
export interface AuditFilter {
  actorId?: string;
  action?: string;
  targetType?: string;
  targetId?: string;
  /** Days as YYYY-MM-DD, in the person's time zone; `to` includes its whole day. */
  from?: string;
  to?: string;
}

export interface AuditAction {
  action: string;
  targetType: string;
}

/** The object of an action: the part before the dot (member.role_changed → member). */
export function objectOf(action: string): string {
  const i = action.indexOf('.');
  return i < 0 ? action : action.slice(0, i);
}

/** The query of a filter: days become the start of `from` and the end of `to` in local time. */
export function filterQuery(f: AuditFilter): URLSearchParams {
  const q = new URLSearchParams();
  if (f.actorId) q.set('actor_id', f.actorId);
  if (f.action) q.set('action', f.action);
  if (f.targetType) q.set('target_type', f.targetType);
  if (f.targetId) q.set('target_id', f.targetId);
  if (f.from) q.set('from', startOfDay(f.from).toISOString());
  if (f.to) {
    const end = startOfDay(f.to);
    end.setDate(end.getDate() + 1);
    q.set('to', end.toISOString());
  }
  return q;
}

function startOfDay(day: string): Date {
  const [y, m, d] = day.split('-').map(Number);
  return new Date(y ?? 1970, (m ?? 1) - 1, d ?? 1);
}

/** A value of a change as text: nothing is an em dash, lists are joined, objects are JSON. */
export function valueText(v: unknown): string {
  if (v === undefined || v === null || v === '') return '—';
  if (typeof v === 'string') return v;
  if (typeof v === 'number' || typeof v === 'boolean') return String(v);
  if (Array.isArray(v) && v.every((x) => typeof x === 'string' || typeof x === 'number')) {
    return v.length ? v.join(', ') : '—';
  }
  return JSON.stringify(v);
}

/** People who acted, from the entries seen, for the filter: one per actor id. */
export function actorsOf(items: AuditEntry[]): { id: string; label: string }[] {
  const seen = new Map<string, string>();
  for (const e of items) if (e.actorId && !seen.has(e.actorId)) seen.set(e.actorId, e.actorLabel);
  return [...seen].map(([id, label]) => ({ id, label })).sort((a, b) => a.label.localeCompare(b.label));
}
