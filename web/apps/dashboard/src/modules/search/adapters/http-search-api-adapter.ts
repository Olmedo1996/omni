import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import { QueryTooShortError, RateLimitedError, SearchTimeoutError } from '../domain/errors';
import {
  type ContactHit,
  type ConversationHit,
  type Filters,
  type Kind,
  type MessageHit,
  type Overview,
  type Page,
  type Range,
  type Section,
  type SectionError,
  STATUSES,
  type Status,
  since,
} from '../domain/search';
import type { SearchApiPort } from '../ports/search-api-port';

/** What customFetch resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The generated functions live in one module that the first screen already loads, so each one an
// adapter imports adds to the initial bundle (ADR-0023). The search page is lazy: the adapter
// calls customFetch with the contract's paths instead, and stays in its lazy chunk.
const BASE = '/api/v1/search';
const get = (path: string, params: URLSearchParams) => customFetch<Res>(`${BASE}${path}?${params}`, { method: 'GET' });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const bad = (res: Res) => new ApiError(res.status);
const status = (v: unknown): Status => ((STATUSES as readonly unknown[]).includes(v) ? (v as Status) : 'open');

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && typeof res.data.code === 'string' ? res.data.code : undefined;
  if (code === 'search_timeout') return new SearchTimeoutError();
  if (code === 'query_too_short') return new QueryTooShortError();
  if (code === 'rate_limited' || res.status === 429) {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new RateLimitedError(Number.isFinite(secs) && secs > 0 ? secs : 60);
  }
  if (res.status === 401) return new UnauthenticatedError();
  return new ApiError(res.status);
}

function items(res: Res, d: unknown): unknown[] {
  if (!isRec(d) || !Array.isArray(d.items)) throw bad(res);
  return d.items as unknown[];
}

const next = (d: unknown) => (isRec(d) && typeof d.next_cursor === 'string' ? d.next_cursor : null);

function toRange(r: unknown): Range[] {
  return isRec(r) && typeof r.start === 'number' && typeof r.end === 'number' ? [{ start: r.start, end: r.end }] : [];
}

export function toMessage(res: Res, m: unknown): MessageHit {
  if (!isRec(m) || typeof m.id !== 'string' || !isRec(m.snippet)) throw bad(res);
  const s = m.snippet;
  return {
    id: m.id,
    conversationId: str(m.conversation_id),
    conversationNumber: num(m.conversation_number),
    seq: num(m.seq),
    inboxId: str(m.inbox_id),
    conversationStatus: status(m.conversation_status),
    contactId: str(m.contact_id),
    contactName: str(m.contact_name),
    kind: m.kind === 'note' ? 'note' : 'message',
    senderType: m.sender_type === 'user' || m.sender_type === 'automation' ? m.sender_type : 'contact',
    senderId: typeof m.sender_id === 'string' ? m.sender_id : null,
    senderLabel: str(m.sender_label),
    createdAt: str(m.created_at),
    attachmentName: str(m.attachment_name),
    snippet: {
      text: str(s.text),
      cutStart: s.cut_start === true,
      cutEnd: s.cut_end === true,
      ranges: Array.isArray(s.ranges) ? (s.ranges as unknown[]).flatMap(toRange) : [],
    },
  };
}

function toConversation(res: Res, c: unknown): ConversationHit {
  if (!isRec(c) || typeof c.id !== 'string') throw bad(res);
  return {
    id: c.id,
    number: num(c.number),
    inboxId: str(c.inbox_id),
    status: status(c.status),
    contactId: str(c.contact_id),
    contactName: str(c.contact_name),
    assigneeId: typeof c.assignee_id === 'string' ? c.assignee_id : null,
    lastActivityAt: str(c.last_activity_at),
  };
}

function toContact(res: Res, c: unknown): ContactHit {
  if (!isRec(c) || typeof c.id !== 'string') throw bad(res);
  return {
    id: c.id,
    name: str(c.name),
    email: str(c.email),
    phone: str(c.phone),
    blocked: c.blocked === true,
    conversations: num(c.conversations),
  };
}

const SECTION_ERRORS: Record<string, SectionError> = {
  search_timeout: 'timeout',
  forbidden: 'forbidden',
  unavailable: 'unavailable',
};

function section<T>(res: Res, d: unknown, map: (res: Res, v: unknown) => T): Section<T> {
  if (d === undefined) return { items: [], nextCursor: null, error: null };
  const error = isRec(d) && typeof d.error === 'string' ? (SECTION_ERRORS[d.error] ?? 'unavailable') : null;
  return { items: items(res, d).map((v) => map(res, v)), nextCursor: next(d), error };
}

function filterParams(q: string, f: Filters, cursor: string | null, withSender: boolean): URLSearchParams {
  const p = new URLSearchParams({ q });
  if (cursor) p.set('cursor', cursor);
  const from = since(f.range, new Date());
  if (from) p.set('since', from.toISOString());
  for (const id of f.inboxIds) p.append('inbox_ids', id);
  for (const s of f.statuses) p.append('status', s);
  if (withSender && f.from) p.set('from', f.from);
  return p;
}

async function page<T>(path: string, p: URLSearchParams, map: (res: Res, v: unknown) => T): Promise<Page<T>> {
  const res = await get(path, p);
  if (res.status !== 200) throw toError(res);
  return { items: items(res, res.data).map((v) => map(res, v)), nextCursor: next(res.data) };
}

export class HttpSearchApiAdapter implements SearchApiPort {
  async overview(q: string, kinds: Exclude<Kind, 'all'>[]): Promise<Overview> {
    const p = new URLSearchParams({ q });
    for (const k of kinds) p.append('types', k);
    const res = await get('', p);
    if (res.status !== 200) throw toError(res);
    const d = isRec(res.data) ? res.data : {};
    return {
      conversations: section(res, d.conversations, toConversation),
      messages: section(res, d.messages, toMessage),
      contacts: section(res, d.contacts, toContact),
    };
  }

  messages(q: string, f: Filters, cursor: string | null): Promise<Page<MessageHit>> {
    return page('/messages', filterParams(q, f, cursor, true), toMessage);
  }

  conversations(q: string, f: Filters, cursor: string | null): Promise<Page<ConversationHit>> {
    return page('/conversations', filterParams(q, f, cursor, false), toConversation);
  }

  contacts(q: string, cursor: string | null): Promise<Page<ContactHit>> {
    const p = new URLSearchParams({ q });
    if (cursor) p.set('cursor', cursor);
    return page('/contacts', p, toContact);
  }
}
