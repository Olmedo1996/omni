// Calls of the iframe to /widget/v1 (spec 0028 §7). The iframe runs on the widget's origin,
// so every call is same-origin; the key and the visitor's token travel in headers.

import type { VisitorState } from '../shared/protocol';

/** A file of a message, or one the visitor just uploaded (spec 0029). */
export interface ApiFile {
  id: string;
  kind: string;
  filename: string;
  content_type: string;
  size: number;
  status?: string;
  failure_reason?: string;
}

export interface ApiMessage {
  id: string;
  seq: number;
  from: 'agent' | 'visitor';
  body: string;
  sender_name: string | null;
  status: string;
  created_at: string;
  attachments?: ApiFile[];
  /** Reactions to the message (spec 0045): the visitor's own and the company's. */
  reactions?: ApiReaction[];
  /** The message this one answers (spec 0055); available false when it is gone. */
  reply_to?: ApiQuote;
  /** Spec 0055: the text changed after it was sent; a deleted message has no text nor files. */
  edited?: boolean;
  deleted?: boolean;
  /** The choices of a message with options (spec 0062) and the one the visitor chose last. */
  options?: ApiOption[];
  chosen_key?: string | null;
  /** The satisfaction survey the message carries (spec 0079), answered in the chat. */
  survey?: ApiSurvey;
}

/** A satisfaction survey as the chat shows it (spec 0079): rating 1 to 5, null before an answer. */
export interface ApiSurvey {
  id: string;
  open: boolean;
  expires_at: string;
  rating: number | null;
  comment: string;
}

/** One choice of a message with options (spec 0062): its key is its position, "1" to "10". */
export interface ApiOption {
  key: string;
  title: string;
  description?: string;
}

/** A quoted message, seen from the visitor's side (spec 0055). */
export interface ApiQuote {
  available: boolean;
  message_id?: string;
  from?: 'visitor' | 'agent';
  excerpt?: string;
}

/** One reaction to a message, seen from the visitor's side (spec 0045). */
export interface ApiReaction {
  emoji: string;
  from: 'visitor' | 'agent';
}

export interface ApiThread {
  conversation: { id: string; status: string; resolved: boolean; last_seq: number } | null;
  messages: ApiMessage[];
  more: boolean;
  seen_seq: number;
}

export interface ApiSent {
  message: ApiMessage | null;
  conversation_id: string | null;
  ask_email: boolean;
}

export interface ContactFields {
  name?: string;
  email?: string;
  phone?: string;
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly fields: { field: string; code: string }[] = [],
  ) {
    super(code || `http ${status}`);
  }
}

export interface Api {
  thread(before?: number): Promise<ApiThread>;
  /** replyTo: the message the visitor quotes (spec 0055). */
  send(
    clientMessageId: string,
    body: string,
    attachmentIds?: string[],
    replyTo?: string,
    option?: { message_id: string; key: string },
  ): Promise<ApiSent>;
  /** Stores a file before the message that carries it (spec 0029). */
  upload(file: File): Promise<ApiFile>;
  /** The bytes of a file: the token goes in a header, so an <img> cannot ask for it itself. */
  content(id: string): Promise<Blob>;
  contact(fields: ContactFields, prechat: boolean): Promise<VisitorState>;
  identify(
    user: { identifier: string; identifierHash: string; claimsHash?: string } & ContactFields,
  ): Promise<VisitorState>;
  seen(seq: number): Promise<void>;
  typing(on: boolean): Promise<void>;
  /** Puts the visitor's reaction on an agent's message; '' takes it off (spec 0045). */
  react(messageId: string, emoji: string): Promise<void>;
  /** Rates a satisfaction survey of the conversation, with an optional comment (spec 0079). */
  answerSurvey(id: string, rating: number, comment: string): Promise<ApiSurvey>;
  resolve(): Promise<void>;
  revoke(): Promise<void>;
}

export function createApi(base: string, credentials: () => { key: string; token: string; pageUrl: string }): Api {
  async function raw(method: string, path: string, body?: BodyInit, type?: string): Promise<Response> {
    const { key, token } = credentials();
    const headers: Record<string, string> = { 'X-Omni-Widget': key, Authorization: `Bearer ${token}` };
    if (type) headers['Content-Type'] = type;
    const res = await fetch(`${base}/widget/v1${path}`, { method, headers, body });
    if (!res.ok) await problem(res);
    return res;
  }
  async function problem(res: Response): Promise<never> {
    const data = (await res.json().catch(() => ({}))) as Record<string, unknown>;
    const fields = Array.isArray(data.errors) ? (data.errors as { field: string; code: string }[]) : [];
    throw new ApiError(res.status, typeof data.code === 'string' ? data.code : '', fields);
  }
  async function call<T>(method: string, path: string, body?: unknown, form?: FormData): Promise<T> {
    const res = await raw(
      method,
      path,
      form ?? (body === undefined ? undefined : JSON.stringify(body)),
      body === undefined ? undefined : 'application/json',
    );
    if (res.status === 204) return undefined as T;
    return (await res.json().catch(() => ({}))) as T;
  }
  return {
    thread: (before) => call('GET', before ? `/conversation?before=${before}` : '/conversation'),
    send: (id, body, attachmentIds, replyTo, option) =>
      call('POST', '/messages', {
        client_message_id: id,
        body,
        page_url: credentials().pageUrl || undefined,
        attachment_ids: attachmentIds?.length ? attachmentIds : undefined,
        reply_to_message_id: replyTo || undefined,
        option: option || undefined,
      }),
    upload: (file) => {
      const form = new FormData();
      form.append('file', file, file.name);
      return call('POST', '/uploads', undefined, form);
    },
    content: async (id) => (await raw('GET', `/attachments/${encodeURIComponent(id)}/content`)).blob(),
    contact: (fields, prechat) => call('PATCH', '/contact', { ...fields, prechat }),
    identify: (u) =>
      call('POST', '/identify', {
        identifier: u.identifier,
        identifier_hash: u.identifierHash,
        name: u.name,
        email: u.email,
        phone: u.phone,
        claims_hash: u.claimsHash,
      }),
    seen: (seq) => call('POST', '/seen', { seq }),
    typing: (on) => call('POST', '/typing', { typing: on }),
    react: (id, emoji) => call('PUT', `/messages/${encodeURIComponent(id)}/reaction`, { emoji }),
    answerSurvey: (id, rating, comment) => call('PUT', `/surveys/${encodeURIComponent(id)}`, { rating, comment }),
    resolve: () => call('POST', '/conversation/resolve'),
    revoke: () => call('POST', '/session/revoke'),
  };
}
