// Satisfaction surveys (spec 0042): the survey of an inbox, the ratings of a conversation, the
// report and the public page's answer. Pure: no I/O.

export const RATINGS = [1, 2, 3, 4, 5] as const;
export type Rating = (typeof RATINGS)[number];

export const TAG_RULES = ['none', 'any', 'none_of'] as const;
export type TagRule = (typeof TAG_RULES)[number];

/** Limits of spec 0042 §5. */
export const MAX_MESSAGE = 500;
export const MAX_COMMENT = 1000;
export const MIN_WINDOW = 1;
export const MAX_WINDOW = 90;
export const MAX_TAGS = 20;

/** The survey of an inbox; version 0 for one that never saved. */
export interface Settings {
  enabled: boolean;
  message: string;
  windowDays: number;
  tagRule: TagRule;
  tags: string[];
  version: number;
}

export interface Response {
  rating: Rating;
  comment: string;
  createdAt: Date;
  updatedAt: Date;
}

/** A survey sent for a resolution of a conversation. */
export interface Survey {
  id: string;
  sentAt: Date;
  expiresAt: Date;
  assigneeId: string | null;
  response: Response | null;
}

export interface DayRange {
  from: string;
  to: string;
}

export interface ReportFilters {
  inboxId?: string;
  teamId?: string;
  agentId?: string;
}

/** The report of a range: surveys sent in it and their answers. */
export interface Report {
  sent: number;
  responses: number;
  satisfied: number;
  /** 0 to 100, null without data. */
  score: number | null;
  responseRate: number | null;
  /** Answers of ratings 1 to 5, in order. */
  byRating: number[];
}

export interface ResponseLine {
  surveyId: string;
  conversationId: string;
  conversationNumber: number;
  contactName: string;
  assigneeId: string | null;
  sentAt: Date;
  rating: Rating;
  comment: string;
  respondedAt: Date;
}

export interface ResponsePage {
  items: ResponseLine[];
  nextCursor: string | null;
}

/** What the public page shows of a survey. */
export interface PublicSurvey {
  company: string;
  open: boolean;
  expiresAt: Date;
  response: Response | null;
}

export type SettingsProblem = 'window' | 'tags' | 'message';

/** The settings a person filled, checked as the backend checks them; null when they pass. */
export function checkSettings(s: Settings): Partial<Record<SettingsProblem, 'invalid' | 'required' | 'too_long'>> {
  const out: Partial<Record<SettingsProblem, 'invalid' | 'required' | 'too_long'>> = {};
  if (!Number.isInteger(s.windowDays) || s.windowDays < MIN_WINDOW || s.windowDays > MAX_WINDOW) out.window = 'invalid';
  if ([...s.message.trim()].length > MAX_MESSAGE) out.message = 'too_long';
  if (s.tagRule !== 'none') {
    const tags = splitTags(s.tags.join(','));
    if (tags.length === 0) out.tags = 'required';
    else if (tags.length > MAX_TAGS) out.tags = 'invalid';
  }
  return out;
}

/** The tags of a comma-separated text: trimmed, lower case, once each. */
export function splitTags(text: string): string[] {
  const out: string[] = [];
  for (const raw of text.split(',')) {
    const t = raw.trim().toLowerCase();
    if (t && !out.includes(t)) out.push(t);
  }
  return out;
}

export const isRating = (n: unknown): n is Rating => typeof n === 'number' && RATINGS.includes(n as Rating);

/** The newest answered survey of a conversation, or null. */
export function latestRating(surveys: Survey[]): Survey | null {
  return surveys.find((s) => s.response !== null) ?? null;
}

/** Lines of a CSV file: a header and rows, separated by commas, CRLF-ended. */
export function toCSV(header: (string | number)[], rows: (string | number)[][]): string {
  const cell = (v: string | number) => {
    const s = String(v);
    return /[",\r\n]/.test(s) || /^[=+\-@]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
  };
  return `${[header, ...rows].map((r) => r.map(cell).join(',')).join('\r\n')}\r\n`;
}
