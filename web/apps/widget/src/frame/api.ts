// Calls of the iframe to /widget/v1 (spec 0028 §7). The iframe runs on the widget's origin,
// so every call is same-origin; the key and the visitor's token travel in headers.

import type { VisitorState } from '../shared/protocol';

export interface ApiMessage {
  id: string;
  seq: number;
  from: 'agent' | 'visitor';
  body: string;
  sender_name: string | null;
  status: string;
  created_at: string;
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
  send(clientMessageId: string, body: string): Promise<ApiSent>;
  contact(fields: ContactFields, prechat: boolean): Promise<VisitorState>;
  identify(user: { identifier: string; identifierHash: string } & ContactFields): Promise<VisitorState>;
  seen(seq: number): Promise<void>;
  typing(on: boolean): Promise<void>;
  resolve(): Promise<void>;
  revoke(): Promise<void>;
}

export function createApi(base: string, credentials: () => { key: string; token: string; pageUrl: string }): Api {
  async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
    const { key, token } = credentials();
    const headers: Record<string, string> = { 'X-Omni-Widget': key, Authorization: `Bearer ${token}` };
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    const res = await fetch(`${base}/widget/v1${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (res.status === 204) return undefined as T;
    const data = (await res.json().catch(() => ({}))) as Record<string, unknown>;
    if (!res.ok) {
      const fields = Array.isArray(data.errors) ? (data.errors as { field: string; code: string }[]) : [];
      throw new ApiError(res.status, typeof data.code === 'string' ? data.code : '', fields);
    }
    return data as T;
  }
  return {
    thread: (before) => call('GET', before ? `/conversation?before=${before}` : '/conversation'),
    send: (id, body) =>
      call('POST', '/messages', { client_message_id: id, body, page_url: credentials().pageUrl || undefined }),
    contact: (fields, prechat) => call('PATCH', '/contact', { ...fields, prechat }),
    identify: (u) =>
      call('POST', '/identify', {
        identifier: u.identifier,
        identifier_hash: u.identifierHash,
        name: u.name,
        email: u.email,
        phone: u.phone,
      }),
    seen: (seq) => call('POST', '/seen', { seq }),
    typing: (on) => call('POST', '/typing', { typing: on }),
    resolve: () => call('POST', '/conversation/resolve'),
    revoke: () => call('POST', '/session/revoke'),
  };
}
