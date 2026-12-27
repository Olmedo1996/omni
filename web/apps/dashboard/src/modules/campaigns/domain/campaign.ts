// Campaigns (spec 0059): an approved WhatsApp template, or a mail, sent to a segment of contacts
// at a set pace.
// The backend decides; this module only shows what it says and what the person may do.

export type Channel = 'whatsapp' | 'email';
export type CampaignStatus = 'draft' | 'scheduled' | 'running' | 'paused' | 'completed' | 'cancelled';
export type ConsentMode = 'granted' | 'not_revoked';
export type Consent = 'unknown' | 'granted' | 'revoked';
export type CampaignAction = 'schedule' | 'pause' | 'resume' | 'cancel';
export type RecipientState = '' | 'pending' | 'sent' | 'failed' | 'skipped' | 'delivered' | 'read' | 'replied';

export const STATUSES: readonly CampaignStatus[] = [
  'draft',
  'scheduled',
  'running',
  'paused',
  'completed',
  'cancelled',
];
export const RECIPIENT_STATES: readonly RecipientState[] = [
  '',
  'pending',
  'sent',
  'delivered',
  'read',
  'replied',
  'failed',
  'skipped',
];

/** A variable of the template: a fixed text or a field of the contact. */
export type Variable = { text: string } | { field: string };

/** The fields of the contact a variable can take; `attr.<key>` adds a custom attribute. */
export const CONTACT_FIELDS = ['first_name', 'name', 'email', 'phone'] as const;

export const NAME_MAX = 120;
export const SUBJECT_MAX = 255;
export const BODY_MAX = 20000;
export const RATE_MIN = 1;
export const RATE_MAX = 600;
export const RATE_DEFAULT = 60;

export interface Campaign {
  id: string;
  name: string;
  inboxId: string;
  channel: Channel;
  templateName: string;
  templateLanguage: string;
  variables: Record<string, Variable>;
  emailSubject: string;
  emailBody: string;
  audienceFilter: string;
  consentMode: ConsentMode;
  ratePerMinute: number;
  status: CampaignStatus;
  scheduledAt: Date | null;
  startedAt: Date | null;
  finishedAt: Date | null;
  pauseReason: string | null;
  version: number;
  createdAt: Date;
}

export interface CampaignPage {
  items: Campaign[];
  nextCursor: string | null;
}

export interface Draft {
  name: string;
  inboxId: string;
  channel: Channel;
  templateName: string;
  templateLanguage: string;
  variables: Record<string, Variable>;
  emailSubject: string;
  emailBody: string;
  audienceFilter: string;
  consentMode: ConsentMode;
  ratePerMinute: number;
}

export interface Preview {
  total: number;
  blocked: number;
  noPhone: number;
  noEmail: number;
  granted: number;
  unknown: number;
  revoked: number;
  receivers: number;
}

export interface Report {
  campaign: Campaign;
  total: number;
  pending: number;
  sending: number;
  sent: number;
  failed: number;
  skipped: number;
  delivered: number;
  read: number;
  replied: number;
  reasons: Record<string, number>;
}

export interface Recipient {
  id: string;
  contactId: string;
  contactName: string;
  status: 'pending' | 'sending' | 'sent' | 'failed' | 'skipped';
  reason: string | null;
  conversationId: string | null;
  sentAt: Date | null;
  delivery: string;
  replied: boolean;
}

export interface RecipientPage {
  items: Recipient[];
  nextCursor: string | null;
}

export interface Keywords {
  optOut: string[];
  optOutReply: string;
  optIn: string[];
  optInReply: string;
  version: number;
}

export interface ConsentEvent {
  id: string;
  status: 'granted' | 'revoked';
  source: string;
  actorName: string | null;
  note: string | null;
  createdAt: Date;
}

/** What a person may do with a campaign in its state. */
export function actionsOf(status: CampaignStatus): CampaignAction[] {
  switch (status) {
    case 'draft':
      return ['schedule'];
    case 'scheduled':
    case 'running':
      return ['pause', 'cancel'];
    case 'paused':
      return ['resume', 'cancel'];
    default:
      return [];
  }
}

/** Whether the report still moves: then the page reads it again now and then. */
export const isLive = (s: CampaignStatus) => s === 'scheduled' || s === 'running';

/** The share of part in total, as a whole percent; null without a total. */
export function percent(part: number, total: number): number | null {
  if (total <= 0) return null;
  return Math.round((part / total) * 100);
}

/** The variables a template body uses, in order of first use ({{1}}, {{first_name}}). */
export function variablesOf(body: string): string[] {
  const out: string[] = [];
  for (const m of body.matchAll(/\{\{\s*([a-z0-9_]{1,32})\s*\}\}/g)) {
    const key = m[1];
    if (key && !out.includes(key)) out.push(key);
  }
  return out;
}

/** Whether every variable has a value to send. */
export function variablesComplete(keys: readonly string[], vars: Record<string, Variable>): boolean {
  return keys.every((k) => {
    const v = vars[k];
    if (!v) return false;
    return 'field' in v ? v.field.trim() !== '' : v.text.trim() !== '';
  });
}

/** The body with each variable shown as what fills it, for the preview. */
export function fillPreview(
  body: string,
  vars: Record<string, Variable>,
  fieldLabel: (field: string) => string,
): string {
  return body.replace(/\{\{\s*([a-z0-9_]{1,32})\s*\}\}/g, (whole, key: string) => {
    const v = vars[key];
    if (!v) return whole;
    if ('field' in v) return v.field ? `[${fieldLabel(v.field)}]` : whole;
    return v.text || whole;
  });
}

export function emptyDraft(): Draft {
  return {
    name: '',
    inboxId: '',
    channel: 'whatsapp',
    templateName: '',
    templateLanguage: '',
    variables: {},
    emailSubject: '',
    emailBody: '',
    audienceFilter: '',
    consentMode: 'granted',
    ratePerMinute: RATE_DEFAULT,
  };
}

export function draftOf(c: Campaign): Draft {
  return {
    name: c.name,
    inboxId: c.inboxId,
    channel: c.channel,
    templateName: c.templateName,
    templateLanguage: c.templateLanguage,
    variables: c.variables,
    emailSubject: c.emailSubject,
    emailBody: c.emailBody,
    audienceFilter: c.audienceFilter === '{"conditions":[]}' ? '' : c.audienceFilter,
    consentMode: c.consentMode,
    ratePerMinute: c.ratePerMinute,
  };
}

/** Minutes the audience takes at the pace, rounded up. */
export function minutesFor(receivers: number, rate: number): number {
  if (receivers <= 0 || rate <= 0) return 0;
  return Math.ceil(receivers / rate);
}

/** A list of words written with commas or new lines. */
export function parseWords(text: string): string[] {
  return text
    .split(/[,\n]/)
    .map((w) => w.trim())
    .filter(Boolean);
}

/** The inbox provider a campaign's channel sends through. */
export const providerOf = (ch: Channel) => (ch === 'email' ? 'email' : 'whatsapp');

const PLACEHOLDER = /\{\{\s*([a-z][a-z0-9_.]*)\s*\}\}/g;
const ATTR_KEY = /^attr\.[a-z0-9_]{1,64}$/;

/** The contact field a mail's text can take: a field of the list or attr.<key>. */
export const isField = (f: string) => (CONTACT_FIELDS as readonly string[]).includes(f) || ATTR_KEY.test(f);

/** The fields a mail's text names that are not ones a contact has, in order of first use. */
export function unknownFields(text: string): string[] {
  const out: string[] = [];
  for (const m of text.matchAll(PLACEHOLDER)) {
    const f = m[1] ?? '';
    if (!isField(f) && !out.includes(f)) out.push(f);
  }
  return out;
}

/** The mail's text with each field shown by its name, for the preview. */
export function mailPreview(text: string, fieldLabel: (field: string) => string): string {
  return text.replace(PLACEHOLDER, (whole, f: string) => (isField(f) ? `[${fieldLabel(f)}]` : whole));
}

/** The text with a field put where the cursor is (at the end without one). */
export function insertField(text: string, field: string, at?: number): { text: string; cursor: number } {
  const token = `{{${field}}}`;
  const pos = at === undefined || at < 0 || at > text.length ? text.length : at;
  return { text: text.slice(0, pos) + token + text.slice(pos), cursor: pos + token.length };
}
