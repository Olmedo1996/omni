import type { WaitingReason } from '@/modules/assignments';
import type { ChosenOption, MessageOptions, OptionsToSend } from './options';
import type { Reaction } from './reactions';

// What the inbox screens work with (spec 0015). Plain data: no framework, no HTTP.

export type ConversationStatus = 'open' | 'pending' | 'snoozed' | 'resolved';
export type DeliveryStatus = 'none' | 'pending' | 'sent' | 'delivered' | 'read' | 'failed' | 'unknown';
export type MessageKind = 'message' | 'note';
export type SenderType = 'contact' | 'user' | 'system' | 'automation' | 'assistant' | 'channel';
export type BodyFormat = 'text' | 'markdown';
export type Priority = 'none' | 'low' | 'medium' | 'high' | 'urgent';
/** What a message carries (spec 0020); attachments are shown as a card, not downloaded yet. */
export type ContentType =
  | 'text'
  | 'image'
  | 'audio'
  | 'video'
  | 'document'
  | 'sticker'
  | 'location'
  | 'contacts'
  | 'unsupported'
  | 'template'
  | 'share'
  | 'story_mention'
  | 'story_reply'
  | 'deleted'
  | 'comment';
export const CONTENT_TYPES: readonly ContentType[] = [
  'text',
  'image',
  'audio',
  'video',
  'document',
  'sticker',
  'location',
  'contacts',
  'unsupported',
  'template',
  'share',
  'story_mention',
  'story_reply',
  'deleted',
  'comment',
];

export const PRIORITIES: readonly Priority[] = ['none', 'low', 'medium', 'high', 'urgent'];
/** Limits of a tag (spec 0018); the backend enforces them, the editor avoids the round trip. */
export const MAX_TAGS = 10;
export const MAX_TAG_LENGTH = 32;

export interface Conversation {
  id: string;
  number: number;
  inboxId: string;
  contactId: string;
  status: ConversationStatus;
  assigneeId: string | null;
  lastSeq: number;
  unread: boolean;
  /** Messages of the contact after this person's read position, at most 99 (spec 0039). */
  unreadCount: number;
  /** Since when the contact waits for a reply of a person (spec 0039); null when nobody waits. */
  awaitingReplySince: Date | null;
  /** Subject of the newest email (spec 0039); empty outside email inboxes. */
  subject: string;
  version: number;
  lastActivityAt: Date;
  createdAt: Date | null;
  priority: Priority;
  tags: string[];
  /** The start of the last message (never a note); empty when there is none. */
  lastMessagePreview: string;
  lastMessageDirection: 'incoming' | 'outgoing' | null;
  firstReplyAt: Date | null;
  /** The team it was handed to (spec 0019); null when it has none. */
  teamId: string | null;
  /** Why automatic assignment has not handed it out yet (spec 0027); null when it has an owner or none is known. */
  waitingReason: WaitingReason | null;
  /** Until when a snoozed conversation waits (spec 0052); null = until the customer writes. */
  snoozedUntil?: Date | null;
  /** Only in the detail (spec 0020): whether free text can be sent now. */
  replyWindow?: ReplyWindow;
  /** Only in the detail (spec 0020): what the channel can send. */
  channel?: ChannelFeatures;
  /** Only in the detail, for a web chat whose contact has used the widget (spec 0028). */
  visitor?: WidgetVisitor;
  /** The SLA it runs now (spec 0034); null when none. */
  sla: ConversationSla | null;
  /** Its custom attribute values (spec 0038): key → number, boolean or string. */
  customAttributes: Record<string, unknown>;
  /** The AI assistant answers it now (spec 0048). */
  assistant: boolean;
  /** The conversation flow that attends it now (spec 0063); null when none does. */
  flow?: { runId: string; name: string; since: Date } | null;
  /** The customer's tone as the AI last read it (spec 0058); null or absent when never read. */
  tone?: ConversationTone | null;
}

/** How the customer sounds (spec 0058). */
export type ToneValue = 'positive' | 'neutral' | 'negative';
export const TONE_VALUES: readonly ToneValue[] = ['positive', 'neutral', 'negative'];

export interface ConversationTone {
  value: ToneValue;
  /** The customer has a real urgency. */
  urgent: boolean;
  /** Why, in one line, in the customer's language. */
  reason: string;
  at: Date;
}

/**
 * The mark the list shows for a tone (spec 0058 §9): only what asks for attention, urgent
 * before upset; a calm or happy customer shows nothing, and neither does a resolved one.
 */
export function toneMark(c: Pick<Conversation, 'tone' | 'status'>): 'urgent' | 'upset' | null {
  if (!c.tone || c.status === 'resolved') return null;
  if (c.tone.urgent) return 'urgent';
  return c.tone.value === 'negative' ? 'upset' : null;
}

/** The targets of an SLA (spec 0034). */
export type SlaTargetKind = 'first_response' | 'next_response' | 'resolution';
export type SlaTargetStatus = 'running' | 'paused' | 'hit' | 'missed';

/** One target of the running SLA: null status when the policy has none or it has not started. */
export interface SlaTarget {
  status: SlaTargetStatus | null;
  dueAt: Date | null;
}

export interface ConversationSla {
  policyId: string;
  policyName: string;
  startedAt: Date;
  firstResponse: SlaTarget;
  nextResponse: SlaTarget;
  resolution: SlaTarget;
}

/** A target counts as at risk this close to its deadline (spec 0034 §9). */
export const SLA_SOON_MS = 15 * 60_000;

/** How the most urgent target of an SLA stands, for the chip of the list and the header. */
export interface SlaUrgency {
  kind: SlaTargetKind;
  /** overdue: its deadline passed and it still runs; missed: recorded as missed; soon: due within 15 minutes. */
  state: 'overdue' | 'missed' | 'soon' | 'running' | 'paused';
  dueAt: Date | null;
}

const SLA_KINDS: SlaTargetKind[] = ['first_response', 'next_response', 'resolution'];
const slaTarget = (s: ConversationSla, k: SlaTargetKind) =>
  k === 'first_response' ? s.firstResponse : k === 'next_response' ? s.nextResponse : s.resolution;

/**
 * The target to show (spec 0034 §9): an overdue one first, then a missed one, then the running
 * one due soonest, then a paused resolution. null when every target is met or has not started.
 */
export function slaUrgency(s: ConversationSla | null, now: Date): SlaUrgency | null {
  if (!s) return null;
  const running = SLA_KINDS.map((kind) => ({ kind, t: slaTarget(s, kind) }))
    .filter((x) => x.t.status === 'running' && x.t.dueAt !== null)
    .sort((a, b) => (a.t.dueAt as Date).getTime() - (b.t.dueAt as Date).getTime());
  const first = running[0];
  if (first && (first.t.dueAt as Date).getTime() <= now.getTime()) {
    return { kind: first.kind, state: 'overdue', dueAt: first.t.dueAt };
  }
  const missed = SLA_KINDS.find((k) => slaTarget(s, k).status === 'missed');
  if (missed) return { kind: missed, state: 'missed', dueAt: slaTarget(s, missed).dueAt };
  if (first) {
    const soon = (first.t.dueAt as Date).getTime() - now.getTime() <= SLA_SOON_MS;
    return { kind: first.kind, state: soon ? 'soon' : 'running', dueAt: first.t.dueAt };
  }
  if (s.resolution.status === 'paused') return { kind: 'resolution', state: 'paused', dueAt: null };
  return null;
}

/** For the at-risk view: the deadline that comes first, missed ones (already past) first. */
export function slaDeadline(s: ConversationSla | null): number {
  if (!s) return Number.POSITIVE_INFINITY;
  const due = SLA_KINDS.map((k) => slaTarget(s, k))
    .filter((t) => (t.status === 'running' || t.status === 'missed') && t.dueAt !== null)
    .map((t) => (t.dueAt as Date).getTime());
  return due.length ? Math.min(...due) : Number.POSITIVE_INFINITY;
}

/** The web chat visitor of a conversation (spec 0028). */
export interface WidgetVisitor {
  /** The visitor has the chat open on the site now. */
  online: boolean;
  /** The page the visitor last wrote from. */
  pageUrl: string | null;
  /** Browser family and system, such as "Firefox, Windows". */
  browser: string | null;
}

/**
 * The channel's customer service window (spec 0020). `none`: the channel has none. `open`: free
 * text until `closesAt`. `closed`: only an approved template.
 */
export interface ReplyWindow {
  state: 'open' | 'closed' | 'none';
  closesAt: Date | null;
  /** Spec 0051: until when a person may still answer with Meta's human agent tag. */
  humanAgentClosesAt?: Date | null;
}

export interface ChannelFeatures {
  templates: boolean;
  /** The contact sees the agent writing, and the inbox hears the contact writing (spec 0028). */
  typing: boolean;
  /** Most characters of a free text message; null when the channel sets none. */
  maxTextLength: number | null;
  /** A mailbox (spec 0035): the composer adds CC, BCC, subject and quoting. */
  email?: boolean;
  /** The contact sees the company's reactions and reacts (spec 0045). */
  reactions?: boolean;
  /** How many days old a message of the contact can be to take a reaction; null for no limit. */
  reactionMaxAgeDays?: number | null;
  /** The contact sees which message a reply answers (spec 0055); otherwise the quote stays in omni. */
  quote?: boolean;
  /** The company may change (edit) or take back (delete) a message it sent (spec 0055). */
  edit?: boolean;
  delete?: boolean;
  /** How many hours after sending it can still be changed; null for no limit. */
  editWindowHours?: number | null;
  /** The contact can tap options (spec 0062): buttons, a list or quick replies; otherwise a numbered text. */
  options?: boolean;
}

/** The window as it stands at `now`: an open one closes on its own at closesAt. */
export function windowAt(w: ReplyWindow | undefined, now: Date): ReplyWindow['state'] {
  if (!w) return 'none';
  if (w.state !== 'open') return w.state;
  const t = now.getTime();
  if (w.closesAt && t < w.closesAt.getTime()) return 'open';
  if (w.humanAgentClosesAt) return t < w.humanAgentClosesAt.getTime() ? 'open' : 'closed';
  return w.closesAt ? 'closed' : 'open';
}

/** The next moment the window changes on its own, or null. */
export function windowDeadline(w: ReplyWindow | undefined, now: Date): Date | null {
  if (w?.state !== 'open') return null;
  for (const d of [w.closesAt, w.humanAgentClosesAt]) if (d && d.getTime() > now.getTime()) return d;
  return null;
}

/** An approved template of the inbox's channel; variables are the keys of the body, in order. */
export interface MessageTemplate {
  name: string;
  language: string;
  category: string;
  body: string;
  variables: string[];
}

export interface TemplatePage {
  items: MessageTemplate[];
  nextCursor: string | null;
}

/** The template with its variables filled in, as the contact will read it. Missing ones stay as {{key}}. */
export function renderTemplate(body: string, values: Readonly<Record<string, string>>): string {
  return body.replace(/\{\{\s*([A-Za-z0-9_]+)\s*\}\}/g, (all, key: string) => {
    const v = values[key]?.trim();
    return v ? v : all;
  });
}

/** Limits of a variable value (spec 0020); the backend enforces them. */
export const MAX_TEMPLATE_VALUE_LENGTH = 1024;

/** Whether every variable has a value within the limit. */
export function templateReady(t: MessageTemplate, values: Readonly<Record<string, string>>): boolean {
  return t.variables.every((k) => {
    const v = values[k]?.trim() ?? '';
    return v !== '' && v.length <= MAX_TEMPLATE_VALUE_LENGTH;
  });
}

/** A tag as the backend stores it: trimmed and lowercase. Empty means "nothing to add". */
export function normalizeTag(raw: string): string {
  return raw.trim().toLowerCase().slice(0, MAX_TAG_LENGTH);
}

/** The tags after adding one: no repeats, no more than MAX_TAGS (the same list if it does not fit). */
export function addTag(tags: readonly string[], raw: string): string[] {
  const tag = normalizeTag(raw);
  if (!tag || tags.includes(tag) || tags.length >= MAX_TAGS) return [...tags];
  return [...tags, tag];
}

export interface Message {
  id: string;
  conversationId: string;
  seq: number;
  direction: 'incoming' | 'outgoing';
  kind: MessageKind;
  body: string;
  /** How the body is written (spec 0039): plain text, or the composer's limited Markdown. */
  format: BodyFormat;
  senderType: SenderType;
  senderId: string | null;
  /**
   * Spec 0031. For an automation, the rule that wrote it (its name), or greeting / out_of_office
   * for an automatic reply of the inbox; null otherwise.
   */
  senderLabel: string | null;
  deliveryStatus: DeliveryStatus;
  failureCode: string | null;
  createdAt: Date;
  contentType: ContentType;
  /** Set when contentType is template. */
  templateName: string | null;
  templateLanguage: string | null;
  /** The files of the message, in order (spec 0029); empty for a text. */
  attachments: Attachment[];
  /** The place of a location message with valid coordinates (spec 0029). */
  location: Location | null;
  /** The people a note mentions (spec 0030); empty otherwise. */
  mentionIds: string[];
  /** The mail side of a message of an email inbox (spec 0035); null or absent otherwise. */
  email?: MessageEmail | null;
  /** The reactions shown on the message (spec 0045), oldest first; absent means none. */
  reactions?: Reaction[];
  /** The message this one quotes (spec 0055); absent or null when it quotes none. */
  replyTo?: Quote | null;
  /** Counts the edits (1: never edited); an edit names the one it read (spec 0055). */
  editVersion?: number;
  /** When the text last changed; null when never. */
  editedAt?: Date | null;
  /** When it was taken back: by deletedBy of the team, or by the contact (deletedByContact). */
  deletedAt?: Date | null;
  deletedBy?: string | null;
  deletedByContact?: boolean;
  /** The kinds of data omni hid before storing the text (spec 0066), never the data. */
  redactions?: string[];
  /** Where a public comment was written (spec 0061); absent for any other message. */
  comment?: MessageComment | null;
  /** On omni's answer to a comment: how it went out. */
  commentReply?: CommentReply | null;
  /** The choices it offered the contact (spec 0062); absent or null when none. */
  options?: MessageOptions | null;
  /** On the contact's answer: what it chose. */
  chosenOption?: ChosenOption | null;
}

export type CommentReply = 'public' | 'private';

/** A public comment of a Facebook or Instagram post (spec 0061). */
export interface MessageComment {
  postRef: string;
  /** Link to the post, always https; null when Meta sent none. */
  postUrl: string | null;
  /** The comment it answers, inside the post's thread of comments. */
  parentRef: string | null;
  hidden: boolean;
  /** The message that answered it privately; null while none did. */
  privateReplyId: string | null;
  /** Until when the one private reply can go. */
  privateReplyUntil: Date;
}

/** An earlier text of a message (spec 0055). retracted: what the contact took back (administrators only). */
export interface MessageVersion {
  id: string;
  body: string;
  format: BodyFormat;
  retracted: boolean;
  /** When this text stopped being the current one. */
  createdAt: Date;
}

/** A change of a sent message: its new text, and the edit version it was read at. */
export interface MessageEdit {
  body: string;
  format: BodyFormat;
  editVersion: number;
}

/** What a person hides in a message by hand (spec 0066 §4.5): parts of its text in characters, all of it, files. */
export interface MessageRedaction {
  ranges: readonly { start: number; end: number }[];
  allText: boolean;
  attachmentIds: readonly string[];
}

/** Whether the channel's time to change the message is still open (no limit when unknown). */
function withinWindow(m: Message, channel: ChannelFeatures | undefined, now: Date): boolean {
  const hours = channel?.editWindowHours;
  return !hours || now.getTime() - m.createdAt.getTime() <= hours * 3_600_000;
}

const SETTLED: readonly DeliveryStatus[] = ['sent', 'delivered', 'read'];

/**
 * Whether the person may edit the message now (spec 0055 §3): only its author, a note always,
 * a message only in a channel that edits, while its window lasts, plain text that arrived. A
 * message with options never changes (spec 0062): the contact may already have chosen one.
 */
export function canEditMessage(
  m: Message,
  me: string | null | undefined,
  channel: ChannelFeatures | undefined,
  now: Date,
): boolean {
  if (m.deletedAt || m.direction !== 'outgoing' || m.senderType !== 'user' || !me || m.senderId !== me) return false;
  if (m.kind === 'note') return true;
  if (!channel?.edit || m.contentType !== 'text' || m.attachments.length > 0 || m.templateName || m.options)
    return false;
  return SETTLED.includes(m.deliveryStatus) && withinWindow(m, channel, now);
}

/**
 * Whether the person may delete the message now (spec 0055 §3): its author or an administrator;
 * a note always, a message only in a channel that deletes and within its window (one that never
 * arrived can always go).
 */
export function canDeleteMessage(
  m: Message,
  me: string | null | undefined,
  admin: boolean,
  channel: ChannelFeatures | undefined,
  now: Date,
): boolean {
  if (m.deletedAt || m.direction !== 'outgoing') return false;
  if (!admin && (m.senderType !== 'user' || !me || m.senderId !== me)) return false;
  if (m.kind === 'note') return true;
  if (!channel?.delete || m.deliveryStatus === 'pending' || m.deliveryStatus === 'unknown') return false;
  return m.deliveryStatus === 'failed' || withinWindow(m, channel, now);
}

/**
 * A quoted message as the quote shows it (spec 0055). A quote that is not available is one
 * omni does not have (another chat, or one before the inbox existed): only that it was a reply.
 */
export type Quote =
  | { available: false }
  | {
      available: true;
      messageId: string;
      senderType: SenderType;
      senderId: string | null;
      senderLabel: string | null;
      direction: 'incoming' | 'outgoing';
      contentType: string;
      /** The start of its text, on one line; empty for a file without caption. */
      excerpt: string;
    };

/** What the composer shows of the message it answers (spec 0055). */
export interface ReplyDraft {
  id: string;
  kind: MessageKind;
  senderType: SenderType;
  senderId: string | null;
  senderLabel: string | null;
  excerpt: string;
  contentType: ContentType;
}

/** The start of a text on one line, at most max characters, as the backend cuts a quote. */
export function excerpt(body: string, max = 140): string {
  const one = body.split(/\s+/).filter(Boolean).join(' ');
  const chars = [...one];
  return chars.length <= max
    ? one
    : `${chars
        .slice(0, max - 1)
        .join('')
        .trimEnd()}…`;
}

/** The reply draft of a message, to answer it from the composer. */
export function replyDraft(m: Message): ReplyDraft {
  return {
    id: m.id,
    kind: m.kind,
    senderType: m.senderType,
    senderId: m.senderId,
    senderLabel: m.senderLabel,
    excerpt: excerpt(m.body),
    contentType: m.contentType,
  };
}

/** A message to the contact never quotes a note (spec 0055 §5): the contact never saw it. */
export function canQuote(kind: MessageKind | 'template', quoted: ReplyDraft): boolean {
  return kind === 'note' || (kind === 'message' && quoted.kind !== 'note');
}

/** Subject, addresses and flags of a mail (spec 0035). Its HTML is read apart. */
export interface MessageEmail {
  subject: string;
  /** The sender's address; empty for a reply, which goes from the mailbox. */
  from: string;
  fromName: string;
  to: string[];
  cc: string[];
  /** Only on replies. */
  bcc: string[];
  autoReply: boolean;
  bounce: boolean;
  hasHtml: boolean;
  hasRemoteImages: boolean;
  /** On a reply: it quotes the previous mail. */
  quotePrevious: boolean;
}

/** The sanitized HTML of a mail, shown only inside a sandboxed frame. */
export interface EmailBody {
  html: string;
  hasRemoteImages: boolean;
}

/** What an agent sets on a reply in an email inbox; absent fields take the defaults. */
export interface EmailReplyOptions {
  cc?: string[];
  bcc?: string[];
  subject?: string;
  quotePrevious?: boolean;
}

/** Most addresses in CC or BCC (spec 0035). */
export const MAX_EMAIL_RECIPIENTS = 50;

/** Whether s looks like one bare address (what the composer accepts as a CC or BCC chip). */
export function isEmailAddress(s: string): boolean {
  return s.length <= 254 && /^[^\s<>,;"()@]+@[^\s<>,;"()@]+\.[^\s<>,;"()@]+$/.test(s);
}

/** The kind of a file (spec 0029): what decides how it is shown and whether an inbox accepts it. */
export type AttachmentKind = 'image' | 'audio' | 'video' | 'document' | 'archive';
export const ATTACHMENT_KINDS: readonly AttachmentKind[] = ['image', 'audio', 'video', 'document', 'archive'];
/** pending: an incoming file still downloading. Only a ready one can be opened. */
export type AttachmentStatus = 'pending' | 'ready' | 'failed';
export type AttachmentFailure = 'too_large' | 'type_not_allowed' | 'unavailable' | 'kind_not_accepted';
export const ATTACHMENT_FAILURES: readonly AttachmentFailure[] = [
  'too_large',
  'type_not_allowed',
  'unavailable',
  'kind_not_accepted',
];

export interface Attachment {
  id: string;
  kind: AttachmentKind;
  filename: string;
  contentType: string;
  /** Bytes; 0 while an incoming file is still downloading. */
  size: number;
  status: AttachmentStatus;
  failureReason: AttachmentFailure | null;
}

export interface Location {
  latitude: number;
  longitude: number;
  name: string | null;
  address: string | null;
}

/** A file the person uploaded and has not sent yet. */
export type UploadedFile = Omit<Attachment, 'status' | 'failureReason'>;

/** What the company's storage allows (spec 0029). */
export interface FileSettings {
  /** Whether files can be uploaded at all (a bucket is configured). */
  enabled: boolean;
  /** Size limit of one file, in bytes. */
  maxBytes: number;
  /** Tile template ({z}/{x}/{y}) for location maps; empty when maps are off. */
  mapTilesUrl: string;
}

/** Most files one message carries (spec 0029 §5). */
export const MAX_FILES_PER_MESSAGE = 10;

/**
 * Where the bytes of a file are served. The browser sends the session cookie with it, so an <img>
 * or <audio> can use it directly; documents come as a download.
 */
export function attachmentUrl(id: string): string {
  return `/api/v1/attachments/${encodeURIComponent(id)}/content`;
}

/** Links to see a place on the two map sites (spec 0029 §9). */
export function mapLinks(l: Location): { osm: string; google: string } {
  const lat = l.latitude.toFixed(6);
  const lon = l.longitude.toFixed(6);
  return {
    osm: `https://www.openstreetmap.org/?mlat=${lat}&mlon=${lon}#map=16/${lat}/${lon}`,
    google: `https://www.google.com/maps/search/?api=1&query=${lat},${lon}`,
  };
}

export type ConversationFilter = 'mine' | 'unassigned' | 'open' | 'resolved' | 'at_risk' | 'assistant' | 'upset';

/** Views of the list without a number on their tab: at risk (spec 0034), the AI's (spec 0048) and the upset (spec 0058). */
export type UncountedFilter = 'at_risk' | 'assistant' | 'upset';

/** What the inbox keeps in its address while one moves between conversations. */
export interface InboxSearch {
  team?: string;
  /** The filter of spec 0038 as JSON, and the saved view it came from. */
  filter?: string;
  view?: string;
}

/** The numbers shown on the tabs; the at-risk and AI views have none. */
export type ConversationCounts = Record<Exclude<ConversationFilter, UncountedFilter>, number>;

export interface ConversationPage {
  items: Conversation[];
  nextCursor: string | null;
}

export interface MessagePage {
  items: Message[];
  hasMore: boolean;
}

export interface TemplateToSend {
  name: string;
  language: string;
  variables: Record<string, string>;
}

export interface OutgoingMessage {
  kind: MessageKind | 'template';
  /** Empty for a template: the backend writes the body from it. */
  body: string;
  /** How the body is written (spec 0039); plain text when absent. */
  format?: BodyFormat;
  /** Required when kind is template. */
  template?: TemplateToSend;
  /** Uploads of the person in this conversation, in the order to send them (spec 0029). */
  attachmentIds?: string[];
  /** People a note mentions (spec 0030), at most ten; only with kind note. */
  mentionIds?: string[];
  /** CC, BCC, subject and quoting of a reply in an email inbox (spec 0035). */
  email?: EmailReplyOptions;
  /** The message of the conversation it answers (spec 0055). */
  replyToMessageId?: string;
  /** Choices for the contact (spec 0062); only with kind message, no files and no quote. */
  options?: OptionsToSend;
  /** Stable per draft: sending twice returns the same message (spec 0012). */
  clientMessageId: string;
  lastSeenSeq: number;
}

/** The messages in seq order, one per id; the newer copy of an id wins (a status update). */
export function mergeMessages(current: readonly Message[], incoming: readonly Message[]): Message[] {
  const byId = new Map<string, Message>();
  for (const m of current) byId.set(m.id, m);
  for (const m of incoming) byId.set(m.id, m);
  return [...byId.values()].sort((a, b) => a.seq - b.seq);
}

/** Last position of a message the contact wrote: what the composer has "seen". */
export function lastContactSeq(messages: readonly Message[]): number {
  let seq = 0;
  for (const m of messages) if (m.senderType === 'contact' && m.seq > seq) seq = m.seq;
  return seq;
}

/** What the filters of the list ask the backend for. */
export function filterParams(f: ConversationFilter): {
  status?: 'open' | 'resolved';
  assignee?: 'me' | 'unassigned';
  sla?: 'at_risk';
  assistant?: boolean;
  tone?: 'upset';
} {
  switch (f) {
    case 'mine':
      return { status: 'open', assignee: 'me' };
    case 'unassigned':
      return { status: 'open', assignee: 'unassigned' };
    case 'open':
      return { status: 'open' };
    case 'resolved':
      return { status: 'resolved' };
    case 'at_risk':
      return { sla: 'at_risk' };
    case 'assistant':
      return { assistant: true };
    case 'upset':
      return { status: 'open', tone: 'upset' };
  }
}

/**
 * Which team's conversations the list shows (spec 0019): those of the person's teams, those with
 * no team, or those of one team. null shows every conversation.
 */
export type TeamScope = 'mine' | 'none' | { teamId: string };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** The scope written in the address (`?team=mine|none|<id>`); anything else is no scope. */
export function parseTeamScope(raw: string | undefined): TeamScope | null {
  if (raw === 'mine' || raw === 'none') return raw;
  return raw && UUID.test(raw) ? { teamId: raw.toLowerCase() } : null;
}

/** The value of `?team=` for a scope; the inverse of parseTeamScope. */
export function teamScopeParam(scope: TeamScope | null): string | undefined {
  if (scope === null) return undefined;
  return typeof scope === 'string' ? scope : scope.teamId;
}

/** What a team scope asks the backend for. */
export function teamParams(scope: TeamScope | null): { team?: 'mine' | 'none'; team_id?: string } {
  if (scope === null) return {};
  return typeof scope === 'string' ? { team: scope } : { team_id: scope.teamId };
}

export interface TagUse {
  tag: string;
  uses: number;
}

/** What the composer of an email inbox starts with: who it goes to, the subject and the CC. */
export interface EmailDefaults {
  to: string;
  subject: string;
  cc: string[];
}

/** "Re: subject" unless it already says so (Re, AW, RV, SV), as the server does. */
export function replySubject(subject: string): string {
  const s = subject.trim();
  if (s === '' || /^\s*(re|aw|rv|sv)\s*:/i.test(s)) return s;
  return `Re: ${s}`;
}

/** The defaults of a reply: the contact's latest mail of the thread, if any. */
export function emailDefaults(messages: readonly Message[]): EmailDefaults | null {
  for (let i = messages.length - 1; i >= 0; i--) {
    const m = messages[i] as Message;
    if (m.direction === 'incoming' && m.email) {
      return { to: m.email.from, subject: replySubject(m.email.subject), cc: m.email.cc };
    }
  }
  return null;
}

/** A value of a custom attribute sent with «Resolver» (spec 0053): a list holds the option id. */
export type ResolveValue = string | number | boolean;
