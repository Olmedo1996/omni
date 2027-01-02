import {
  assignConversation,
  bulkConversations,
  claimConversation,
  countConversations,
  getAttachmentSettings,
  getConversation,
  listConversationMessages,
  listConversations,
  listConversationTags,
  listInboxTemplates,
  markConversationRead,
  reopenConversation,
  resolveConversation,
  sendConversationMessage,
  setConversationPriority,
  setConversationTags,
  setConversationTeam,
  setConversationTyping,
  snoozeConversation,
  uploadConversationFile,
} from '@omni/api-client';
import { customFetch } from '@omni/api-client/custom-fetch';
import type { BulkAction as ApiBulkAction, OptionsToSend as ApiOptionsToSend } from '@omni/api-client/schemas';
import { isWaitingReason } from '@/modules/assignments';
import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import { BULK_REASONS, type BulkAction, type BulkItem, type BulkRequest, type BulkResult } from '../domain/bulk';
import type { ChannelCount } from '../domain/channel-count';
import {
  ATTACHMENT_FAILURES,
  ATTACHMENT_KINDS,
  type Attachment,
  CONTENT_TYPES,
  type CommentReply,
  type Conversation,
  type ConversationCounts,
  type ConversationFilter,
  type ConversationPage,
  type ConversationSla,
  type ConversationTone,
  type DeliveryStatus,
  type EmailBody,
  type FileSettings,
  filterParams,
  type Location,
  type Message,
  type MessageComment,
  type MessageEdit,
  type MessageEmail,
  type MessagePage,
  type MessageRedaction,
  type MessageTemplate,
  type MessageVersion,
  type OutgoingMessage,
  PRIORITIES,
  type Priority,
  type Quote,
  type ReplyWindow,
  type ResolveValue,
  type SenderType,
  type SlaTarget,
  type TagUse,
  type TeamScope,
  type TemplatePage,
  TONE_VALUES,
  teamParams,
  type UploadedFile,
} from '../domain/conversation';
import {
  AlreadyClaimedError,
  AttachmentNotAvailableError,
  AttachmentNotReadyError,
  AttachmentNotSupportedError,
  AttachmentTooLargeError,
  AttachmentTypeNotAllowedError,
  BulkKeyReusedError,
  ChannelError,
  CommentError,
  ForbiddenError,
  InvalidMessageError,
  InvalidTagsError,
  MacroChangedError,
  MessageChangeError,
  NewMessagesError,
  NotAssignableError,
  NotAssigneeError,
  NotFoundError,
  OptionsError,
  RateLimitedError,
  ReplyToNotFoundError,
  ReplyWindowClosedError,
  RequiredAttributesMissingError,
  ScheduleError,
  StorageUnavailableError,
  TemplateNotFoundError,
  TemplateVariablesError,
  TooManyConversationsError,
  UnknownTeamError,
  VersionConflictError,
} from '../domain/errors';
import type { MessageOptions, OptionsToSend } from '../domain/options';
import type { Reaction, ReactionActor, ReactionDelivery } from '../domain/reactions';
import type { ScheduleChange, ScheduledMessage, ScheduledStatus, ScheduleToSend } from '../domain/scheduled';
import {
  ACTIVITY_KINDS,
  type Activity,
  type ActivityKind,
  ASSISTANT_REASONS,
  FLOW_END_REASONS,
} from '../domain/timeline';
import type { ConversationsApiPort } from '../ports/conversations-api-port';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const num = (v: unknown): v is number => typeof v === 'number';
/** How many of a contact's conversations the panel lists (spec 0039). */
const PREVIOUS_LIMIT = 20;
const nullableStr = (v: unknown): string | null => (str(v) ? v : null);

const bad = (res: Res) => new ApiError(res.status);

const CODES: Record<string, () => Error> = {
  already_claimed: () => new AlreadyClaimedError(),
  invalid_schedule: () => new ScheduleError('invalid_schedule'),
  too_many_scheduled: () => new ScheduleError('too_many_scheduled'),
  schedule_done: () => new ScheduleError('schedule_done'),
  new_messages: () => new NewMessagesError(),
  not_assignee: () => new NotAssigneeError(),
  not_assignable: () => new NotAssignableError(),
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
  version_conflict: () => new VersionConflictError(),
  invalid_tags: () => new InvalidTagsError(),
  unknown_team: () => new UnknownTeamError(),
  reply_window_closed: () => new ReplyWindowClosedError(),
  reply_to_not_found: () => new ReplyToNotFoundError(),
  not_author: () => new MessageChangeError('not_author'),
  edit_unsupported: () => new MessageChangeError('edit_unsupported'),
  edit_expired: () => new MessageChangeError('edit_expired'),
  delete_unsupported: () => new MessageChangeError('delete_unsupported'),
  delete_expired: () => new MessageChangeError('delete_expired'),
  message_pending: () => new MessageChangeError('message_pending'),
  change_rejected: () => new MessageChangeError('change_rejected'),
  invalid_range: () => new MessageChangeError('invalid_range'),
  file_not_in_message: () => new MessageChangeError('file_not_in_message'),
  private_reply_used: () => new CommentError('private_reply_used'),
  private_reply_expired: () => new CommentError('private_reply_expired'),
  not_a_comment: () => new CommentError('not_a_comment'),
  comment_rejected: () => new CommentError('comment_rejected'),
  options_with_files: () => new OptionsError('options_with_files'),
  options_not_allowed: () => new OptionsError('options_not_allowed'),
  template_not_found: () => new TemplateNotFoundError(),
  template_variables: () => new TemplateVariablesError(),
  invalid_message: () => new InvalidMessageError(),
  credentials_invalid: () => new ChannelError('credentials_invalid'),
  not_connected: () => new ChannelError('not_connected'),
  provider_unavailable: () => new ChannelError('provider_unavailable'),
  capability_unsupported: () => new ChannelError('capability_unsupported'),
  too_many_conversations: () => new TooManyConversationsError(),
  idempotency_key_reused: () => new BulkKeyReusedError(),
  macro_changed: () => new MacroChangedError(),
  attachment_not_available: () => new AttachmentNotAvailableError(),
  attachment_not_ready: () => new AttachmentNotReadyError(),
  attachment_too_large: () => new AttachmentTooLargeError(),
  attachment_type_not_allowed: () => new AttachmentTypeNotAllowedError(),
  invalid_attachment: () => new AttachmentTypeNotAllowedError(),
  storage_unavailable: () => new StorageUnavailableError(),
};

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && str(res.data.code) ? res.data.code : undefined;
  if (code === 'rate_limited') {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new RateLimitedError(Number.isFinite(secs) && secs > 0 ? secs : 60);
  }
  if (code === 'required_attributes_missing') {
    const errs = isRec(res.data) && Array.isArray(res.data.errors) ? res.data.errors : [];
    return new RequiredAttributesMissingError(
      errs
        .filter(isRec)
        .map((e) => e.field)
        .filter(str),
    );
  }
  if (code === 'attachment_not_supported_by_channel') {
    const meta = isRec(res.data) && isRec(res.data.meta) ? res.data.meta : {};
    return new AttachmentNotSupportedError(nullableStr(meta.attachment_id));
  }
  const known = code ? CODES[code] : undefined;
  if (known) return known();
  if (res.status === 401) return new UnauthenticatedError();
  return new ApiError(res.status);
}

function ensure(res: Res, ok: number): void {
  if (res.status !== ok) throw toError(res);
}

const STATUSES = ['open', 'pending', 'snoozed', 'resolved'];
const DELIVERY: DeliveryStatus[] = ['none', 'pending', 'sent', 'delivered', 'read', 'failed', 'unknown'];

function toConversation(res: Res, c: unknown): Conversation {
  if (
    !isRec(c) ||
    !str(c.id) ||
    !num(c.number) ||
    !str(c.inbox_id) ||
    !str(c.contact_id) ||
    !str(c.status) ||
    !STATUSES.includes(c.status) ||
    !num(c.last_seq) ||
    !num(c.version) ||
    !str(c.last_activity_at)
  ) {
    throw bad(res);
  }
  return {
    id: c.id,
    number: c.number,
    inboxId: c.inbox_id,
    contactId: c.contact_id,
    status: c.status as Conversation['status'],
    assigneeId: nullableStr(c.assignee_id),
    lastSeq: c.last_seq,
    unread: c.unread === true,
    unreadCount: num(c.unread_count) ? Math.min(99, Math.max(0, c.unread_count)) : 0,
    awaitingReplySince: str(c.awaiting_reply_since) ? new Date(c.awaiting_reply_since) : null,
    subject: str(c.subject) ? c.subject : '',
    version: c.version,
    lastActivityAt: new Date(c.last_activity_at),
    createdAt: str(c.created_at) ? new Date(c.created_at) : null,
    priority: PRIORITIES.find((p) => p === c.priority) ?? 'none',
    tags: Array.isArray(c.tags) ? c.tags.filter(str) : [],
    lastMessagePreview: str(c.last_message_preview) ? c.last_message_preview : '',
    lastMessageDirection:
      c.last_message_direction === 'incoming' || c.last_message_direction === 'outgoing'
        ? c.last_message_direction
        : null,
    firstReplyAt: str(c.first_reply_at) ? new Date(c.first_reply_at) : null,
    teamId: nullableStr(c.team_id),
    waitingReason: isWaitingReason(c.waiting_reason) ? c.waiting_reason : null,
    snoozedUntil: str(c.snoozed_until) ? new Date(c.snoozed_until) : null,
    ...(toWindow(c.reply_window) ? { replyWindow: toWindow(c.reply_window) } : {}),
    ...(isRec(c.channel)
      ? {
          channel: {
            templates: c.channel.templates === true,
            typing: c.channel.typing === true,
            email: c.channel.email === true,
            reactions: c.channel.reactions === true,
            quote: c.channel.quote === true,
            options: c.channel.options === true,
            edit: c.channel.edit === true,
            delete: c.channel.delete === true,
            editWindowHours: num(c.channel.edit_window_hours) ? c.channel.edit_window_hours : null,
            reactionMaxAgeDays: num(c.channel.reaction_max_age_days) ? c.channel.reaction_max_age_days : null,
            maxTextLength: num(c.channel.max_text_length) ? c.channel.max_text_length : null,
          },
        }
      : {}),
    sla: toSla(c.sla),
    customAttributes: isRec(c.custom_attributes) ? c.custom_attributes : {},
    assistant: c.assistant === true,
    flow:
      isRec(c.flow) && str(c.flow.run_id) && str(c.flow.since)
        ? { runId: c.flow.run_id, name: str(c.flow.name) ? c.flow.name : '', since: new Date(c.flow.since) }
        : null,
    tone: toTone(c.tone),
    ...(isRec(c.visitor)
      ? {
          visitor: {
            online: c.visitor.online === true,
            pageUrl: str(c.visitor.page_url) ? c.visitor.page_url : null,
            browser: str(c.visitor.browser) ? c.visitor.browser : null,
          },
        }
      : {}),
  };
}

const SLA_STATUSES = ['running', 'paused', 'hit', 'missed'];

function toSlaTarget(t: unknown): SlaTarget {
  if (!isRec(t)) return { status: null, dueAt: null };
  return {
    status: str(t.status) && SLA_STATUSES.includes(t.status) ? (t.status as SlaTarget['status']) : null,
    dueAt: str(t.due_at) ? new Date(t.due_at) : null,
  };
}

function toTone(v: unknown): ConversationTone | null {
  if (!isRec(v) || !str(v.at)) return null;
  const value = TONE_VALUES.find((x) => x === v.value);
  if (!value) return null;
  return { value, urgent: v.urgent === true, reason: str(v.reason) ? v.reason : '', at: new Date(v.at) };
}

function toSla(s: unknown): ConversationSla | null {
  if (!isRec(s) || !str(s.policy_id)) return null;
  return {
    policyId: s.policy_id,
    policyName: str(s.policy_name) ? s.policy_name : '',
    startedAt: str(s.started_at) ? new Date(s.started_at) : new Date(0),
    firstResponse: toSlaTarget(s.first_response),
    nextResponse: toSlaTarget(s.next_response),
    resolution: toSlaTarget(s.resolution),
  };
}

function toWindow(w: unknown): ReplyWindow | undefined {
  if (!isRec(w) || (w.state !== 'open' && w.state !== 'closed' && w.state !== 'none')) return undefined;
  return {
    state: w.state,
    closesAt: str(w.closes_at) ? new Date(w.closes_at) : null,
    humanAgentClosesAt: str(w.human_agent_closes_at) ? new Date(w.human_agent_closes_at) : null,
  };
}

function toTemplate(res: Res, t: unknown): MessageTemplate {
  if (
    !isRec(t) ||
    !str(t.name) ||
    !str(t.language) ||
    !str(t.category) ||
    !str(t.body) ||
    !Array.isArray(t.variables) ||
    !t.variables.every(str)
  ) {
    throw bad(res);
  }
  return { name: t.name, language: t.language, category: t.category, body: t.body, variables: t.variables };
}

/** A file the backend describes; an unknown kind or reason from a newer backend is kept as a document. */
function toAttachment(a: unknown): Attachment[] {
  if (!isRec(a) || !str(a.id) || !str(a.filename) || !str(a.content_type) || !num(a.size)) return [];
  const status = a.status === 'pending' || a.status === 'failed' ? a.status : 'ready';
  return [
    {
      id: a.id,
      kind: ATTACHMENT_KINDS.find((k) => k === a.kind) ?? 'document',
      filename: a.filename,
      contentType: a.content_type,
      size: a.size,
      status,
      failureReason:
        status === 'failed' ? (ATTACHMENT_FAILURES.find((r) => r === a.failure_reason) ?? 'unavailable') : null,
    },
  ];
}

function toLocation(l: unknown): Location | null {
  if (!isRec(l) || !num(l.latitude) || !num(l.longitude)) return null;
  if (Math.abs(l.latitude) > 90 || Math.abs(l.longitude) > 180) return null;
  return {
    latitude: l.latitude,
    longitude: l.longitude,
    name: str(l.name) && l.name.trim() ? l.name : null,
    address: str(l.address) && l.address.trim() ? l.address : null,
  };
}

function toMessage(res: Res, m: unknown): Message {
  if (
    !isRec(m) ||
    !str(m.id) ||
    !str(m.conversation_id) ||
    !num(m.seq) ||
    !str(m.body) ||
    !str(m.created_at) ||
    (m.direction !== 'incoming' && m.direction !== 'outgoing') ||
    (m.kind !== 'message' && m.kind !== 'note') ||
    (m.sender_type !== 'contact' &&
      m.sender_type !== 'user' &&
      m.sender_type !== 'system' &&
      m.sender_type !== 'automation' &&
      m.sender_type !== 'assistant' &&
      m.sender_type !== 'channel') ||
    !str(m.delivery_status) ||
    !DELIVERY.includes(m.delivery_status as DeliveryStatus)
  ) {
    throw bad(res);
  }
  return {
    id: m.id,
    conversationId: m.conversation_id,
    seq: m.seq,
    direction: m.direction,
    kind: m.kind,
    body: m.body,
    senderType: m.sender_type,
    senderId: nullableStr(m.sender_id),
    senderLabel: nullableStr(m.sender_label),
    format: m.format === 'markdown' ? 'markdown' : 'text',
    deliveryStatus: m.delivery_status as DeliveryStatus,
    failureCode: nullableStr(m.failure_code),
    createdAt: new Date(m.created_at),
    // An unknown kind from a newer backend shows as unsupported, never breaks the thread.
    contentType:
      CONTENT_TYPES.find((c) => c === m.content_type) ?? (m.content_type === undefined ? 'text' : 'unsupported'),
    templateName: nullableStr(m.template_name),
    templateLanguage: nullableStr(m.template_language),
    attachments: Array.isArray(m.attachments) ? m.attachments.flatMap(toAttachment) : [],
    location: toLocation(m.location),
    mentionIds: Array.isArray(m.mention_ids) ? m.mention_ids.filter(str) : [],
    email: toMessageEmail(m.email),
    reactions: toReactions(m.reactions),
    replyTo: toQuote(m.reply_to),
    editVersion: num(m.edit_version) ? m.edit_version : 1,
    editedAt: str(m.edited_at) ? new Date(m.edited_at) : null,
    deletedAt: str(m.deleted_at) ? new Date(m.deleted_at) : null,
    deletedBy: nullableStr(m.deleted_by),
    deletedByContact: m.deleted_by_contact === true,
    redactions: Array.isArray(m.redactions) ? m.redactions.filter(str) : [],
    comment: toComment(m.comment),
    commentReply: m.comment_reply === 'public' || m.comment_reply === 'private' ? m.comment_reply : null,
    options: toOptions(m.options),
    chosenOption:
      isRec(m.chosen_option) && str(m.chosen_option.key) && str(m.chosen_option.title)
        ? { key: m.chosen_option.key, title: m.chosen_option.title }
        : null,
  };
}

function toOptions(o: unknown): MessageOptions | null {
  if (!isRec(o) || !Array.isArray(o.items)) return null;
  const items = o.items.flatMap((i: unknown) =>
    isRec(i) && str(i.key) && str(i.title)
      ? [{ key: i.key, title: i.title, description: nullableStr(i.description) }]
      : [],
  );
  if (items.length === 0) return null;
  return {
    items,
    listButton: nullableStr(o.list_button),
    chosenKey: nullableStr(o.chosen_key),
    chosenAt: str(o.chosen_at) ? new Date(o.chosen_at) : null,
  };
}

/** Options as the API takes them; empty descriptions are left out. */
export function toApiOptions(o: OptionsToSend): ApiOptionsToSend {
  return {
    items: o.items.map((i) => ({ title: i.title, ...(i.description ? { description: i.description } : {}) })),
    ...(o.listButton ? { list_button: o.listButton } : {}),
  };
}

function toComment(c: unknown): MessageComment | null {
  if (!isRec(c) || !str(c.post_ref) || !str(c.private_reply_until)) return null;
  return {
    postRef: c.post_ref,
    // Only an https link is ever opened from the thread.
    postUrl: str(c.post_url) && c.post_url.startsWith('https://') ? c.post_url : null,
    parentRef: nullableStr(c.parent_ref),
    hidden: c.hidden === true,
    privateReplyId: nullableStr(c.private_reply_id),
    privateReplyUntil: new Date(c.private_reply_until),
  };
}

const ACTORS: readonly ReactionActor[] = ['contact', 'business', 'user'];
const REACTION_DELIVERY: readonly ReactionDelivery[] = ['pending', 'sent', 'failed'];

function toReactions(v: unknown): Reaction[] {
  if (!Array.isArray(v)) return [];
  return v.flatMap((r: unknown): Reaction[] => {
    if (!isRec(r) || !str(r.emoji) || !ACTORS.includes(r.actor as ReactionActor) || !str(r.reacted_at)) return [];
    return [
      {
        emoji: r.emoji,
        actor: r.actor as ReactionActor,
        userId: nullableStr(r.user_id),
        reactedAt: new Date(r.reacted_at),
        delivery: REACTION_DELIVERY.find((d) => d === r.delivery) ?? null,
        failureCode: nullableStr(r.failure_code),
      },
    ];
  });
}

const SENDER_TYPES: readonly SenderType[] = ['contact', 'user', 'system', 'automation', 'assistant', 'channel'];

/** The quote of a message (spec 0055); null when it quotes none, unavailable when unreadable. */
function toQuote(q: unknown): Quote | null {
  if (!isRec(q)) return null;
  if (q.available !== true || !str(q.message_id)) return { available: false };
  return {
    available: true,
    messageId: q.message_id,
    senderType: SENDER_TYPES.find((s) => s === q.sender_type) ?? 'system',
    senderId: nullableStr(q.sender_id),
    senderLabel: nullableStr(q.sender_label),
    direction: q.direction === 'outgoing' ? 'outgoing' : 'incoming',
    contentType: str(q.content_type) ? q.content_type : 'text',
    excerpt: str(q.excerpt) ? q.excerpt : '',
  };
}

function toMessageEmail(e: unknown): MessageEmail | null {
  if (!isRec(e)) return null;
  const list = (v: unknown) => (Array.isArray(v) ? v.filter(str) : []);
  return {
    subject: str(e.subject) ? e.subject : '',
    from: str(e.from) ? e.from : '',
    fromName: str(e.from_name) ? e.from_name : '',
    to: list(e.to),
    cc: list(e.cc),
    bcc: list(e.bcc),
    autoReply: e.auto_reply === true,
    bounce: e.bounce === true,
    hasHtml: e.has_html === true,
    hasRemoteImages: e.has_remote_images === true,
    quotePrevious: e.quote_previous === true,
  };
}

const OUTCOMES = ['changed', 'unchanged', 'failed', 'not_processed'] as const;

/** The action as the API takes it: one flat object, only the fields of its type. */
function toApiAction(a: BulkAction): ApiBulkAction {
  switch (a.type) {
    case 'assign':
      return { type: a.type, user_id: a.userId };
    case 'set_team':
      return { type: a.type, team_id: a.teamId };
    case 'add_tags':
    case 'remove_tags':
      return { type: a.type, tags: a.tags };
    case 'set_priority':
      return { type: a.type, priority: a.priority };
    case 'apply_macro':
      return { type: a.type, macro_id: a.macroId, macro_version: a.macroVersion };
    default:
      return { type: a.type };
  }
}

/** One item per conversation, in the order of the request: the id comes from the request. */
function toBulkResult(res: Res, ids: readonly string[]): BulkResult {
  const d = res.data as unknown;
  if (!isRec(d) || !Array.isArray(d.items) || d.items.length !== ids.length) throw bad(res);
  const items = d.items.map((i, n): BulkItem => {
    const outcome = isRec(i) ? OUTCOMES.find((o) => o === i.outcome) : undefined;
    if (!isRec(i) || !outcome) throw bad(res);
    return {
      conversationId: ids[n] ?? '',
      outcome,
      reason: BULK_REASONS.find((r) => r === i.reason) ?? (outcome === 'failed' ? 'forbidden' : null),
      detail: nullableStr(i.detail),
    };
  });
  const s = isRec(d.summary) ? d.summary : {};
  const n = (v: unknown) => (num(v) ? v : 0);
  return {
    duplicate: d.duplicate === true,
    summary: {
      changed: n(s.changed),
      unchanged: n(s.unchanged),
      failed: n(s.failed),
      notProcessed: n(s.not_processed),
    },
    items,
  };
}

const etag = (version: number) => ({ headers: { 'If-Match': `"${version}"` } });
const PAGE = 30;

export class HttpConversationsApiAdapter implements ConversationsApiPort {
  async list(
    filter: ConversationFilter,
    team: TeamScope | null,
    cursor: string | null,
    advanced?: string,
  ): Promise<ConversationPage> {
    const res = await listConversations({
      ...filterParams(filter),
      ...teamParams(team),
      limit: PAGE,
      ...(cursor ? { cursor } : {}),
      ...(advanced ? { filter: advanced } : {}),
    });
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return { items: d.items.map((c) => toConversation(res, c)), nextCursor: nullableStr(d.next_cursor) };
  }

  async byContact(contactId: string, channel?: string): Promise<Conversation[]> {
    // Every status, newest activity first; the server keeps to the inboxes the person sees (spec 0039 §3).
    const res = await listConversations({
      contact_id: contactId,
      limit: PREVIOUS_LIMIT,
      ...(channel ? { channel } : {}),
    });
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return d.items.map((c) => toConversation(res, c));
  }

  async contactChannels(contactId: string): Promise<ChannelCount[]> {
    // customFetch keeps this call out of the initial bundle (ADR-0023).
    const res = await customFetch<Res>(`/api/v1/conversations/channels?contact_id=${encodeURIComponent(contactId)}`);
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return d.items.map((x: unknown) => {
      if (!isRec(x) || typeof x.channel !== 'string' || typeof x.count !== 'number') throw bad(res);
      return { channel: x.channel, count: x.count };
    });
  }

  async counts(): Promise<ConversationCounts> {
    const res = await countConversations();
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !num(d.mine) || !num(d.unassigned) || !num(d.open) || !num(d.resolved)) throw bad(res);
    return { mine: d.mine, unassigned: d.unassigned, open: d.open, resolved: d.resolved };
  }

  async get(id: string): Promise<Conversation> {
    const res = await getConversation(id);
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async messages(id: string, beforeSeq: number | null): Promise<MessagePage> {
    const res = await listConversationMessages(id, { limit: 50, ...(beforeSeq ? { before_seq: beforeSeq } : {}) });
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return { items: d.items.map((m) => toMessage(res, m)), hasMore: d.has_more === true };
  }

  async activity(id: string): Promise<Activity[]> {
    // customFetch keeps this call out of the initial bundle (ADR-0023): see the automations adapter.
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/events`);
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return d.items.flatMap((e): Activity[] => {
      if (!isRec(e) || !str(e.id) || !str(e.created_at) || !ACTIVITY_KINDS.some((k) => k === e.kind)) return [];
      const actor = e.actor_type;
      return [
        {
          id: e.id,
          kind: e.kind as ActivityKind,
          at: new Date(e.created_at),
          actorType:
            actor === 'contact' || actor === 'system' || actor === 'automation' || actor === 'assistant'
              ? actor
              : 'user',
          actorId: nullableStr(e.actor_id),
          actorLabel: str(e.actor_label) ? e.actor_label : null,
          targetId: nullableStr(e.target_id),
          reason:
            e.reason === 'owner_unavailable' ||
            e.reason === 'access_lost' ||
            e.reason === 'window_closed' ||
            e.reason === 'undeliverable' ||
            ASSISTANT_REASONS.some((r) => r === e.reason) ||
            FLOW_END_REASONS.some((r) => r === e.reason)
              ? (e.reason as Activity['reason'])
              : null,
          rating: e.kind === 'csat_received' && /^[1-5]$/.test(str(e.reason) ? e.reason : '') ? Number(e.reason) : null,
          fields: Array.isArray(e.fields) ? e.fields.filter(str) : [],
        },
      ];
    });
  }

  async messageEmail(id: string, messageId: string): Promise<EmailBody> {
    // customFetch keeps this call out of the initial bundle (ADR-0023).
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/messages/${messageId}/email`);
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !str(d.html)) throw bad(res);
    return { html: d.html, hasRemoteImages: d.has_remote_images === true };
  }

  async send(id: string, message: OutgoingMessage): Promise<Message> {
    const res = await sendConversationMessage(
      id,
      message.kind === 'template' && message.template
        ? {
            kind: 'template',
            template: {
              name: message.template.name,
              language: message.template.language,
              variables: message.template.variables,
            },
            client_message_id: message.clientMessageId,
            last_seen_seq: message.lastSeenSeq,
          }
        : {
            kind: message.kind,
            ...(message.body !== '' || !message.attachmentIds?.length ? { body: message.body } : {}),
            ...(message.attachmentIds?.length ? { attachment_ids: message.attachmentIds } : {}),
            ...(message.mentionIds?.length ? { mention_ids: message.mentionIds } : {}),
            ...(message.replyToMessageId ? { reply_to_message_id: message.replyToMessageId } : {}),
            ...(message.options ? { options: toApiOptions(message.options) } : {}),
            ...(message.format === 'markdown' ? { format: 'markdown' as const } : {}),
            ...(message.email
              ? {
                  email: {
                    ...(message.email.cc ? { cc: message.email.cc } : {}),
                    ...(message.email.bcc ? { bcc: message.email.bcc } : {}),
                    ...(message.email.subject !== undefined ? { subject: message.email.subject } : {}),
                    ...(message.email.quotePrevious !== undefined
                      ? { quote_previous: message.email.quotePrevious }
                      : {}),
                  },
                }
              : {}),
            client_message_id: message.clientMessageId,
            last_seen_seq: message.lastSeenSeq,
          },
    );
    if (res.status !== 200 && res.status !== 201) throw toError(res);
    return toMessage(res, res.data);
  }

  async templates(inboxId: string, cursor: string | null): Promise<TemplatePage> {
    const res = await listInboxTemplates(inboxId, cursor ? { cursor } : undefined);
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return { items: d.items.map((t) => toTemplate(res, t)), nextCursor: nullableStr(d.next_cursor) };
  }

  async stopFlow(id: string): Promise<Conversation> {
    // customFetch keeps this call out of the initial bundle (ADR-0023).
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/flow/stop`, { method: 'POST' });
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async stopAssistant(id: string): Promise<Conversation> {
    // customFetch keeps this call out of the initial bundle (ADR-0023).
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/assistant/stop`, { method: 'POST' });
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async claim(id: string): Promise<Conversation> {
    const res = await claimConversation(id);
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async assign(id: string, userId: string | null, version: number): Promise<Conversation> {
    const res = await assignConversation(id, { user_id: userId }, etag(version));
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async resolve(id: string, version: number, attributes?: Record<string, ResolveValue>): Promise<Conversation> {
    const res = await resolveConversation(id, attributes ? { attributes } : {}, etag(version));
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async reopen(id: string, version: number): Promise<Conversation> {
    const res = await reopenConversation(id, etag(version));
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async snooze(id: string, until: Date | null): Promise<Conversation> {
    const res = await snoozeConversation(id, { until: until ? until.toISOString() : null });
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async setPriority(id: string, priority: Priority, version: number): Promise<Conversation> {
    const res = await setConversationPriority(id, { priority }, etag(version));
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async setTags(id: string, tags: string[]): Promise<Conversation> {
    const res = await setConversationTags(id, { tags });
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async tagSuggestions(): Promise<TagUse[]> {
    const res = await listConversationTags();
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return d.items.flatMap((i) => (isRec(i) && str(i.tag) && num(i.uses) ? [{ tag: i.tag, uses: i.uses }] : []));
  }

  async setTeam(id: string, teamId: string | null, version: number): Promise<Conversation> {
    const res = await setConversationTeam(id, { team_id: teamId }, etag(version));
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async bulk(request: BulkRequest): Promise<BulkResult> {
    const res = await bulkConversations({
      idempotency_key: request.key,
      conversation_ids: request.conversationIds,
      action: toApiAction(request.action),
    });
    ensure(res, 200);
    return toBulkResult(res, request.conversationIds);
  }

  async setReaction(id: string, messageId: string, emoji: string): Promise<Reaction[]> {
    // customFetch keeps this call out of the initial bundle (ADR-0023).
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/messages/${messageId}/reaction`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ emoji }),
    });
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d)) throw bad(res);
    return toReactions(d.reactions);
  }

  async editMessage(id: string, messageId: string, edit: MessageEdit): Promise<Message> {
    // customFetch keeps these calls out of the initial bundle (ADR-0023).
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/messages/${messageId}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ body: edit.body, format: edit.format, edit_version: edit.editVersion }),
    });
    ensure(res, 200);
    return toMessage(res, res.data);
  }

  async replyComment(
    id: string,
    messageId: string,
    kind: CommentReply,
    body: string,
    clientMessageId: string,
  ): Promise<Message> {
    // customFetch keeps these calls out of the initial bundle (ADR-0023).
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/messages/${messageId}/${kind}-reply`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ body, client_message_id: clientMessageId }),
    });
    if (res.status !== 200) ensure(res, 201);
    return toMessage(res, res.data);
  }

  async setCommentHidden(id: string, messageId: string, hidden: boolean): Promise<Message> {
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/messages/${messageId}/hidden`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ hidden }),
    });
    ensure(res, 200);
    return toMessage(res, res.data);
  }

  async redactMessage(id: string, messageId: string, r: MessageRedaction): Promise<Message> {
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/messages/${messageId}/redact`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ranges: r.ranges, all_text: r.allText, attachment_ids: r.attachmentIds }),
    });
    ensure(res, 200);
    return toMessage(res, res.data);
  }

  async deleteMessage(id: string, messageId: string): Promise<void> {
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/messages/${messageId}`, { method: 'DELETE' });
    ensure(res, 204);
  }

  async messageVersions(id: string, messageId: string): Promise<MessageVersion[]> {
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/messages/${messageId}/versions`);
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return d.items.flatMap((v: unknown): MessageVersion[] =>
      isRec(v) && str(v.id) && str(v.body) && str(v.created_at)
        ? [
            {
              id: v.id,
              body: v.body,
              format: v.format === 'markdown' ? 'markdown' : 'text',
              retracted: v.retracted === true,
              createdAt: new Date(v.created_at),
            },
          ]
        : [],
    );
  }

  async markRead(id: string, seq: number): Promise<void> {
    const res = await markConversationRead(id, { seq });
    ensure(res, 204);
  }

  async setTyping(id: string, typing: boolean): Promise<void> {
    const res = await setConversationTyping(id, { typing });
    ensure(res, 204);
  }

  async fileSettings(): Promise<FileSettings> {
    const res = await getAttachmentSettings();
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || typeof d.enabled !== 'boolean' || !num(d.max_bytes)) throw bad(res);
    return { enabled: d.enabled, maxBytes: d.max_bytes, mapTilesUrl: str(d.map_tiles_url) ? d.map_tiles_url : '' };
  }

  async upload(conversationId: string, file: File): Promise<UploadedFile> {
    const res = await uploadConversationFile(conversationId, { file });
    ensure(res, 201);
    const [a] = toAttachment({ ...(res.data as object), status: 'ready' });
    if (!a) throw bad(res);
    const { status: _s, failureReason: _f, ...uploaded } = a;
    return uploaded;
  }

  // Spec 0083. customFetch keeps these calls out of the initial bundle (ADR-0023).
  async scheduled(id: string): Promise<ScheduledMessage[]> {
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/scheduled-messages`, { method: 'GET' });
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return d.items.map((m) => toScheduled(res, m));
  }

  async schedule(id: string, m: ScheduleToSend): Promise<ScheduledMessage> {
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/scheduled-messages`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        body: m.body,
        ...(m.format ? { format: m.format } : {}),
        send_at: m.sendAt.toISOString(),
        cancel_on_reply: m.cancelOnReply,
        client_id: m.clientId,
      }),
    });
    if (res.status !== 200) ensure(res, 201);
    return toScheduled(res, res.data);
  }

  async updateScheduled(id: string, scheduledId: string, c: ScheduleChange): Promise<ScheduledMessage> {
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/scheduled-messages/${scheduledId}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        body: c.body,
        ...(c.format ? { format: c.format } : {}),
        send_at: c.sendAt.toISOString(),
        cancel_on_reply: c.cancelOnReply,
        version: c.version,
      }),
    });
    ensure(res, 200);
    return toScheduled(res, res.data);
  }

  async cancelScheduled(id: string, scheduledId: string): Promise<void> {
    const res = await customFetch<Res>(`/api/v1/conversations/${id}/scheduled-messages/${scheduledId}`, {
      method: 'DELETE',
    });
    ensure(res, 204);
  }
}

const SCHEDULED_STATUSES: readonly ScheduledStatus[] = ['pending', 'sent', 'skipped', 'failed', 'cancelled'];

function toScheduled(res: Res, m: unknown): ScheduledMessage {
  if (
    !isRec(m) ||
    !str(m.id) ||
    !str(m.author_id) ||
    !str(m.body) ||
    !str(m.send_at) ||
    !str(m.status) ||
    !SCHEDULED_STATUSES.includes(m.status as ScheduledStatus) ||
    !num(m.version)
  )
    throw bad(res);
  return {
    id: m.id,
    authorId: m.author_id,
    body: m.body,
    format: m.format === 'markdown' ? 'markdown' : 'text',
    sendAt: new Date(m.send_at),
    cancelOnReply: m.cancel_on_reply === true,
    status: m.status as ScheduledStatus,
    reason: str(m.reason) ? m.reason : null,
    version: m.version,
  };
}
