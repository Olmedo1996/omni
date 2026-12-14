import {
  assignConversation,
  claimConversation,
  countConversations,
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
} from '@omni/api-client';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  CONTENT_TYPES,
  type Conversation,
  type ConversationCounts,
  type ConversationFilter,
  type ConversationPage,
  type DeliveryStatus,
  filterParams,
  type Message,
  type MessagePage,
  type MessageTemplate,
  type OutgoingMessage,
  PRIORITIES,
  type Priority,
  type ReplyWindow,
  type TagUse,
  type TeamScope,
  type TemplatePage,
  teamParams,
} from '../domain/conversation';
import {
  AlreadyClaimedError,
  ChannelError,
  ForbiddenError,
  InvalidMessageError,
  InvalidTagsError,
  NewMessagesError,
  NotAssignableError,
  NotAssigneeError,
  NotFoundError,
  RateLimitedError,
  ReplyWindowClosedError,
  TemplateNotFoundError,
  TemplateVariablesError,
  UnknownTeamError,
  VersionConflictError,
} from '../domain/errors';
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
const nullableStr = (v: unknown): string | null => (str(v) ? v : null);

const bad = (res: Res) => new ApiError(res.status);

const CODES: Record<string, () => Error> = {
  already_claimed: () => new AlreadyClaimedError(),
  new_messages: () => new NewMessagesError(),
  not_assignee: () => new NotAssigneeError(),
  not_assignable: () => new NotAssignableError(),
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
  version_conflict: () => new VersionConflictError(),
  invalid_tags: () => new InvalidTagsError(),
  unknown_team: () => new UnknownTeamError(),
  reply_window_closed: () => new ReplyWindowClosedError(),
  template_not_found: () => new TemplateNotFoundError(),
  template_variables: () => new TemplateVariablesError(),
  invalid_message: () => new InvalidMessageError(),
  credentials_invalid: () => new ChannelError('credentials_invalid'),
  not_connected: () => new ChannelError('not_connected'),
  provider_unavailable: () => new ChannelError('provider_unavailable'),
  capability_unsupported: () => new ChannelError('capability_unsupported'),
};

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && str(res.data.code) ? res.data.code : undefined;
  if (code === 'rate_limited') {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new RateLimitedError(Number.isFinite(secs) && secs > 0 ? secs : 60);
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
    ...(toWindow(c.reply_window) ? { replyWindow: toWindow(c.reply_window) } : {}),
    ...(isRec(c.channel)
      ? {
          channel: {
            templates: c.channel.templates === true,
            maxTextLength: num(c.channel.max_text_length) ? c.channel.max_text_length : null,
          },
        }
      : {}),
  };
}

function toWindow(w: unknown): ReplyWindow | undefined {
  if (!isRec(w) || (w.state !== 'open' && w.state !== 'closed' && w.state !== 'none')) return undefined;
  return { state: w.state, closesAt: str(w.closes_at) ? new Date(w.closes_at) : null };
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
    (m.sender_type !== 'contact' && m.sender_type !== 'user' && m.sender_type !== 'system') ||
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
    deliveryStatus: m.delivery_status as DeliveryStatus,
    failureCode: nullableStr(m.failure_code),
    createdAt: new Date(m.created_at),
    // An unknown kind from a newer backend shows as unsupported, never breaks the thread.
    contentType:
      CONTENT_TYPES.find((c) => c === m.content_type) ?? (m.content_type === undefined ? 'text' : 'unsupported'),
    templateName: nullableStr(m.template_name),
    templateLanguage: nullableStr(m.template_language),
  };
}

const etag = (version: number) => ({ headers: { 'If-Match': `"${version}"` } });
const PAGE = 30;

export class HttpConversationsApiAdapter implements ConversationsApiPort {
  async list(filter: ConversationFilter, team: TeamScope | null, cursor: string | null): Promise<ConversationPage> {
    const res = await listConversations({
      ...filterParams(filter),
      ...teamParams(team),
      limit: PAGE,
      ...(cursor ? { cursor } : {}),
    });
    ensure(res, 200);
    const d = res.data as unknown;
    if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
    return { items: d.items.map((c) => toConversation(res, c)), nextCursor: nullableStr(d.next_cursor) };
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
            body: message.body,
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

  async resolve(id: string, version: number): Promise<Conversation> {
    const res = await resolveConversation(id, etag(version));
    ensure(res, 200);
    return toConversation(res, res.data);
  }

  async reopen(id: string, version: number): Promise<Conversation> {
    const res = await reopenConversation(id, etag(version));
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

  async markRead(id: string, seq: number): Promise<void> {
    const res = await markConversationRead(id, { seq });
    ensure(res, 204);
  }
}
