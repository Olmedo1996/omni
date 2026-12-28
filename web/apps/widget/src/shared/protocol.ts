// Messages between the page of the site (the loader, sdk.js) and the widget's iframe
// (spec 0028 §7). Both sides post with an exact target origin and accept a message only from
// the other window, from its origin, with v: 1 and a type of this closed list.

export const PROTOCOL_VERSION = 1;

export type FieldMode = 'off' | 'optional' | 'required';

export interface PublicConfig {
  inbox_name: string;
  color: string;
  welcome_title: string;
  welcome_tagline: string;
  reply_time: 'few_minutes' | 'few_hours' | 'one_day';
  position: 'left' | 'right';
  locale: string;
  prechat: { enabled: boolean; message: string; name: FieldMode; email: FieldMode; phone: FieldMode };
  email_collect: boolean;
  end_conversation: boolean;
  hmac_required: boolean;
  online: boolean;
  agents: { id: string; name: string }[];
  /** Spec 0029: whether the visitor may attach files, the largest one and the kinds taken. */
  allow_attachments?: boolean;
  max_bytes?: number;
  accepted_kinds?: string[];
}

export interface VisitorState {
  id: string;
  verified: boolean;
  has_name: boolean;
  has_email: boolean;
  has_phone: boolean;
  has_conversation: boolean;
}

export interface Session {
  token: string | null;
  widget_url: string;
  config: PublicConfig;
  visitor: VisitorState;
}

export interface User {
  identifier: string;
  identifierHash: string;
  name?: string;
  email?: string;
  phone?: string;
  /** HMAC of identifier, email and phone, one per line: the site vouches for both (spec 0065). */
  claimsHash?: string;
}

/** What the page tells the iframe. */
export type ToFrame =
  | {
      v: 1;
      type: 'init';
      key: string;
      token: string;
      config: PublicConfig;
      visitor: VisitorState;
      locale?: string;
      page_url?: string;
    }
  | { v: 1; type: 'open' }
  | { v: 1; type: 'close' }
  | { v: 1; type: 'set-user'; user: User }
  | { v: 1; type: 'set-locale'; locale: string }
  | { v: 1; type: 'reset' };

/** What the iframe tells the page. */
export type ToPage =
  | { v: 1; type: 'ready' }
  | { v: 1; type: 'close' }
  | { v: 1; type: 'unread'; count: number }
  | { v: 1; type: 'message'; message: { id: string; from: 'agent' | 'visitor'; body: string } }
  | { v: 1; type: 'expired' }
  | { v: 1; type: 'reset-done' };

const toFrameTypes = new Set<string>(['init', 'open', 'close', 'set-user', 'set-locale', 'reset']);
const toPageTypes = new Set<string>(['ready', 'close', 'unread', 'message', 'expired', 'reset-done']);

function isObject(x: unknown): x is Record<string, unknown> {
  return typeof x === 'object' && x !== null;
}

function hasType(data: unknown, types: Set<string>): boolean {
  return isObject(data) && data.v === PROTOCOL_VERSION && typeof data.type === 'string' && types.has(data.type);
}

/** Reads a message for the iframe, or null when it is not one. */
export function readToFrame(data: unknown): ToFrame | null {
  if (!hasType(data, toFrameTypes)) return null;
  const d = data as Record<string, unknown>;
  switch (d.type) {
    case 'init':
      return typeof d.key === 'string' && typeof d.token === 'string' && isObject(d.config) && isObject(d.visitor)
        ? (d as unknown as ToFrame)
        : null;
    case 'set-user': {
      const u = d.user;
      return isObject(u) && typeof u.identifier === 'string' && typeof u.identifierHash === 'string'
        ? (d as unknown as ToFrame)
        : null;
    }
    case 'set-locale':
      return typeof d.locale === 'string' ? (d as unknown as ToFrame) : null;
    default:
      return d as unknown as ToFrame;
  }
}

/** Reads a message for the page, or null when it is not one. */
export function readToPage(data: unknown): ToPage | null {
  if (!hasType(data, toPageTypes)) return null;
  const d = data as Record<string, unknown>;
  if (d.type === 'unread' && typeof d.count !== 'number') return null;
  if (d.type === 'message' && !isObject(d.message)) return null;
  return d as unknown as ToPage;
}

/** scheme://host[:port] of a URL, or null. */
export function originOf(url: string): string | null {
  try {
    const u = new URL(url);
    return u.protocol === 'https:' || u.protocol === 'http:' ? u.origin : null;
  } catch {
    return null;
  }
}
