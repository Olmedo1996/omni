/** The built-in rules that hide sensitive data (spec 0066 §5.1), in the order the page shows them. */
export const BUILTIN_RULES = ['card', 'secret', 'ar_tax_id', 'ar_bank_account', 'br_tax_id'] as const;
export type BuiltinRule = (typeof BUILTIN_RULES)[number];

/** Limits of the company rules (spec 0066 §5.2). */
export const MAX_CUSTOM_RULES = 10;
export const MAX_RULE_NAME = 60;
export const MAX_PATTERN = 300;
export const MAX_TEST_TEXT = 2000;

export interface CustomRule {
  /** Empty until saved: omni gives it one. */
  id: string;
  name: string;
  pattern: string;
}

export interface PrivacySettings {
  rules: BuiltinRule[];
  custom: CustomRule[];
  /** 0 until saved once. */
  version: number;
}

export interface TestResult {
  text: string;
  found: string[];
}

export type RuleProblem = 'name_required' | 'name_too_long' | 'pattern_required' | 'pattern_too_long';

/** What is wrong with each company rule before it is sent, by index; the server checks the pattern. */
export function checkCustomRules(rules: CustomRule[]): Record<number, RuleProblem> {
  const out: Record<number, RuleProblem> = {};
  rules.forEach((r, i) => {
    const name = r.name.trim();
    if (!name) out[i] = 'name_required';
    else if ([...name].length > MAX_RULE_NAME) out[i] = 'name_too_long';
    else if (!r.pattern.trim()) out[i] = 'pattern_required';
    else if ([...r.pattern].length > MAX_PATTERN) out[i] = 'pattern_too_long';
  });
  return out;
}

/**
 * The kind a message lists as hidden (spec 0066 §7), split in a built-in rule or the name of a
 * company rule, so the panel can name it.
 */
export function redactionLabel(kind: string): { builtin: BuiltinRule | 'manual' | 'retention' } | { custom: string } {
  if (kind.startsWith('custom:')) return { custom: kind.slice('custom:'.length) };
  if ((BUILTIN_RULES as readonly string[]).includes(kind) || kind === 'manual' || kind === 'retention') {
    return { builtin: kind as BuiltinRule | 'manual' | 'retention' };
  }
  return { custom: kind };
}

/** The stages of a review of the history (spec 0066 §4.6), in the order it goes through them. */
export const REVIEW_STAGES = ['messages', 'receipts', 'readings', 'done'] as const;
export type ReviewStage = (typeof REVIEW_STAGES)[number];
export type ReviewStatus = 'running' | 'done' | 'failed';

export interface HistoryReview {
  id: string;
  status: ReviewStatus;
  stage: ReviewStage;
  scanned: number;
  /** Messages in which it hid something. */
  changed: number;
  /** Receipts and texts read from files in which it hid something. */
  changedOther: number;
  createdAt: string;
  finishedAt: string | null;
}

/** How far a review went, as the number of stages it finished (0 to 3). */
export function reviewStep(r: HistoryReview): number {
  return Math.min(REVIEW_STAGES.indexOf(r.stage), REVIEW_STAGES.length - 1);
}

/** Spec 0085: how long the company keeps resolved conversations and files; null is off. */
export interface Retention {
  conversationDays: number | null;
  fileDays: number | null;
  keepTag: string;
  version: number;
  lastRunAt: Date | null;
  lastConversations: number;
  lastFiles: number;
}

export type RetentionInput = Pick<Retention, 'conversationDays' | 'fileDays' | 'keepTag' | 'version'>;

export const RETENTION_LIMITS = { minConversationDays: 30, minFileDays: 7, maxDays: 3650 } as const;

/** Whether the days fit their kind: off, or within its bounds. */
export function validDays(days: number | null, min: number): boolean {
  return days === null || (Number.isInteger(days) && days >= min && days <= RETENTION_LIMITS.maxDays);
}

/** Whether saving next deletes more than saved did: a kind turned on or a shorter time. */
export function deletesMore(saved: Retention, next: RetentionInput): boolean {
  const more = (a: number | null, b: number | null) => b !== null && (a === null || b < a);
  return more(saved.conversationDays, next.conversationDays) || more(saved.fileDays, next.fileDays);
}
