// State and behavior of the widget inside the iframe, without Preact: the components render
// State and call these methods. The page (the loader) talks to it with ToFrame messages.

import type { PublicConfig, ToFrame, ToPage, User, VisitorState } from '../shared/protocol';
import {
  type Api,
  ApiError,
  type ApiFile,
  type ApiMessage,
  type ApiOption,
  type ApiQuote,
  type ApiReaction,
  type ApiSurvey,
  type ApiThread,
  type ContactFields,
} from './api';
import { type Locale, type MessageKey, pickLocale } from './i18n';

export type Screen = 'waiting' | 'home' | 'prechat' | 'chat';

export interface Message {
  id: string;
  seq: number;
  from: 'agent' | 'visitor';
  body: string;
  senderName: string | null;
  createdAt: string;
  /** Files of the message, in order (spec 0029). */
  files: ApiFile[];
  /** Reactions to the message (spec 0045). */
  reactions: ApiReaction[];
  /** The message it answers (spec 0055), null for none. */
  quote: ApiQuote | null;
  /** Spec 0055: changed after it was sent, or taken back. */
  edited?: boolean;
  deleted?: boolean;
  /** An agent's choices for the visitor (spec 0062), and the one it chose last. */
  options?: ApiOption[];
  chosenKey?: string | null;
  /** On the visitor's own message that answered options: what it chose. */
  option?: { message_id: string; key: string };
  /** The satisfaction survey the message carries (spec 0079). */
  survey?: ApiSurvey;
  /** Only on the visitor's messages not yet stored. */
  local?: 'sending' | 'failed';
}

/** A file the visitor attached to the message being written. */
export interface Draft {
  key: string;
  name: string;
  state: 'uploading' | 'ready' | 'failed';
  file?: ApiFile;
}

/** Most files one message carries (spec 0029 §5). */
export const MAX_FILES = 10;

export interface State {
  screen: Screen;
  open: boolean;
  locale: Locale;
  config: PublicConfig | null;
  visitor: VisitorState | null;
  conversation: { id: string; resolved: boolean } | null;
  messages: Message[];
  more: boolean;
  seenSeq: number;
  agentTyping: string | null;
  askEmail: boolean;
  emailSaved: string | null;
  /** A problem shown over the chat: the visitor cannot write until it goes away. */
  blocked: MessageKey | null;
  error: MessageKey | null;
  fieldErrors: Record<string, MessageKey>;
  /** Files attached to the message being written. */
  drafts: Draft[];
  /** The message the visitor answers (spec 0055), shown over the composer. */
  replyTo: Message | null;
}

export interface Socket {
  close(): void;
}

export interface Deps {
  api: (creds: () => { key: string; token: string; pageUrl: string }) => Api;
  post: (m: ToPage) => void;
  connect: (key: string, token: string, onFrame: (data: unknown) => void, onClose: () => void) => Socket;
  newId: () => string;
  visible: () => boolean;
  setTimeout: (fn: () => void, ms: number) => unknown;
  clearTimeout: (id: unknown) => void;
  navigatorLanguage: string;
}

const TYPING_EVERY = 3000; // resend "typing" at most this often while the visitor writes
const TYPING_IDLE = 4000; // stop "typing" after this long without a key
const AGENT_TYPING_FOR = 8000; // an agent's "typing" fades if no frame confirms it
const MAX_BACKOFF = 30_000;

function fromApi(m: ApiMessage): Message {
  return {
    id: m.id,
    seq: m.seq,
    from: m.from,
    body: m.body,
    senderName: m.sender_name,
    createdAt: m.created_at,
    files: Array.isArray(m.attachments) ? m.attachments : [],
    reactions: Array.isArray(m.reactions) ? m.reactions : [],
    quote: m.reply_to && typeof m.reply_to.available === 'boolean' ? m.reply_to : null,
    edited: m.edited === true,
    deleted: m.deleted === true,
    ...(Array.isArray(m.options) && m.options.length > 0
      ? { options: m.options, chosenKey: typeof m.chosen_key === 'string' ? m.chosen_key : null }
      : {}),
    ...(m.survey && typeof m.survey.id === 'string' ? { survey: m.survey } : {}),
  };
}

/** How a quote of the message reads (spec 0055): its first words, or nothing for files only. */
function quoteOf(m: Message): ApiQuote {
  return { available: true, message_id: m.id, from: m.from, excerpt: m.body.slice(0, 140) };
}

const FILE_ERRORS: Record<string, MessageKey> = {
  attachment_too_large: 'files.tooLarge',
  attachment_kind_not_accepted: 'files.notAccepted',
  attachment_type_not_allowed: 'files.notAccepted',
  invalid_attachment: 'files.notAccepted',
  attachments_disabled: 'files.disabled',
  storage_unavailable: 'files.storage',
};

/** Required or optional fields of the form before the chat that the visitor has not filled. */
export function missingPrechat(config: PublicConfig, visitor: VisitorState): ('name' | 'email' | 'phone')[] {
  if (!config.prechat.enabled || visitor.has_conversation) return [];
  const has = { name: visitor.has_name, email: visitor.has_email, phone: visitor.has_phone };
  return (['name', 'email', 'phone'] as const).filter((f) => config.prechat[f] !== 'off' && !has[f]);
}

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export class Controller {
  state: State;
  private listeners = new Set<() => void>();
  private key = '';
  private token = '';
  private pageUrl = '';
  private api: Api;
  private socket: Socket | null = null;
  private backoff = 1000;
  private reconnect: unknown = null;
  private typingSentAt = 0;
  private typingStop: unknown = null;
  private agentTypingTimer: unknown = null;
  private refreshing: Promise<void> | null = null;
  private refreshAgain = false;
  private known = new Set<string>();
  private unread = -1;
  private urls = new Map<string, Promise<string>>();

  constructor(private readonly d: Deps) {
    this.api = d.api(() => ({ key: this.key, token: this.token, pageUrl: this.pageUrl }));
    this.state = {
      screen: 'waiting',
      open: false,
      locale: pickLocale(d.navigatorLanguage),
      config: null,
      visitor: null,
      conversation: null,
      messages: [],
      more: false,
      seenSeq: 0,
      agentTyping: null,
      askEmail: false,
      emailSaved: null,
      blocked: null,
      error: null,
      fieldErrors: {},
      drafts: [],
      replyTo: null,
    };
  }

  subscribe(fn: () => void): () => void {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }

  private set(patch: Partial<State>) {
    this.state = { ...this.state, ...patch };
    for (const fn of this.listeners) fn();
    this.afterChange();
  }

  /** A message from the page. */
  receive(m: ToFrame) {
    switch (m.type) {
      case 'init':
        void this.init(m);
        break;
      case 'open':
        this.set({ open: true });
        break;
      case 'close':
        this.set({ open: false });
        break;
      case 'set-user':
        void this.setUser(m.user);
        break;
      case 'set-locale':
        this.set({ locale: pickLocale(m.locale, this.state.locale) });
        break;
      case 'reset':
        void this.reset();
        break;
    }
  }

  private async init(m: Extract<ToFrame, { type: 'init' }>) {
    const renewed = this.token !== '' && this.key === m.key;
    this.key = m.key;
    this.token = m.token;
    this.pageUrl = m.page_url ?? '';
    const locale = pickLocale(m.locale, m.config.locale, this.d.navigatorLanguage);
    const blocked = m.config.hmac_required && !m.visitor.verified ? 'error.identity' : null;
    if (renewed) {
      // A new token after the old one expired: keep what is on screen and retry what failed.
      this.set({ config: m.config, visitor: m.visitor, locale, blocked });
      this.socket?.close();
      this.socket = null;
      this.maybeConnect();
      for (const msg of this.state.messages.filter((x) => x.local === 'failed')) void this.retry(msg.id);
      return;
    }
    this.closeSocket();
    this.known.clear();
    this.unread = -1;
    for (const url of this.urls.values())
      void url.then(
        (u) => URL.revokeObjectURL(u),
        () => undefined,
      );
    this.urls.clear();
    this.set({
      drafts: [],
      replyTo: null,
      config: m.config,
      visitor: m.visitor,
      locale,
      blocked,
      screen: m.visitor.has_conversation ? 'chat' : 'home',
      conversation: null,
      messages: [],
      more: false,
      seenSeq: 0,
      askEmail: false,
      emailSaved: null,
      error: null,
    });
    if (m.visitor.has_conversation) {
      await this.refresh();
      this.maybeConnect();
    }
  }

  /** From the home screen: the form before the chat when it asks something, else the chat. */
  start() {
    const { config, visitor } = this.state;
    if (!config || !visitor) return;
    this.set({ screen: missingPrechat(config, visitor).length > 0 ? 'prechat' : 'chat', fieldErrors: {} });
  }

  close() {
    this.d.post({ v: 1, type: 'close' });
  }

  async submitPrechat(fields: ContactFields) {
    const { config } = this.state;
    if (!config) return;
    const errors: Record<string, MessageKey> = {};
    for (const f of ['name', 'email', 'phone'] as const) {
      const v = fields[f]?.trim() ?? '';
      if (config.prechat[f] === 'required' && v === '') errors[f] = 'prechat.required';
      else if (f === 'email' && v !== '' && !EMAIL.test(v)) errors[f] = 'prechat.invalid';
    }
    if (Object.keys(errors).length > 0) {
      this.set({ fieldErrors: errors });
      return;
    }
    try {
      const visitor = await this.api.contact(fields, true);
      this.set({ visitor, screen: 'chat', fieldErrors: {}, error: null });
      this.maybeConnect();
    } catch (e) {
      this.fail(e);
    }
  }

  async send(text: string) {
    const body = text.trim();
    const drafts = this.state.drafts;
    if ((body === '' && drafts.length === 0) || this.state.blocked) return;
    if (drafts.some((d) => d.state !== 'ready')) return;
    if (body.length > 4000) {
      this.set({ error: 'error.tooLong' });
      return;
    }
    const id = this.d.newId();
    const local: Message = {
      id,
      seq: Number.MAX_SAFE_INTEGER,
      from: 'visitor',
      body,
      senderName: null,
      createdAt: new Date().toISOString(),
      files: drafts.flatMap((d) => (d.file ? [d.file] : [])),
      reactions: [],
      quote: this.state.replyTo ? quoteOf(this.state.replyTo) : null,
      local: 'sending',
    };
    this.known.add(id);
    this.set({ messages: [...this.state.messages, local], error: null, screen: 'chat', drafts: [], replyTo: null });
    this.stopTyping();
    await this.deliver(id, body, local.files, local.quote?.message_id);
  }

  async retry(id: string) {
    const m = this.state.messages.find((x) => x.id === id && x.local === 'failed');
    if (!m) return;
    this.patchMessage(id, { local: 'sending' });
    await this.deliver(id, m.body, m.files, m.quote?.message_id, m.option);
  }

  /** A tap on an option of an agent's message (spec 0062): the visitor answers with its title. */
  async choose(messageId: string, key: string) {
    if (this.state.blocked) return;
    const offered = this.state.messages.find((x) => x.id === messageId && !x.deleted);
    const picked = offered?.options?.find((o) => o.key === key);
    if (!offered || !picked) return;
    const id = this.d.newId();
    const option = { message_id: messageId, key };
    const local: Message = {
      id,
      seq: Number.MAX_SAFE_INTEGER,
      from: 'visitor',
      body: picked.title,
      senderName: null,
      createdAt: new Date().toISOString(),
      files: [],
      reactions: [],
      quote: null,
      option,
      local: 'sending',
    };
    this.known.add(id);
    // The tap marks the choice at once; the stored message confirms it.
    const messages = this.state.messages.map((x) => (x.id === messageId ? { ...x, chosenKey: key } : x));
    this.set({ messages: [...messages, local], error: null, screen: 'chat' });
    this.stopTyping();
    await this.deliver(id, picked.title, [], undefined, option);
  }

  /** «Responder» on a message (spec 0055): the next message quotes it; null takes the quote away. */
  quote(id: string | null) {
    const m = id === null ? null : this.state.messages.find((x) => x.id === id && !x.local && !x.deleted);
    this.set({ replyTo: m ?? null });
  }

  /** Uploads files the visitor picked, dropped or pasted; each one shows while it uploads. */
  attach(files: File[]) {
    const config = this.state.config;
    if (!config?.allow_attachments || files.length === 0) return;
    const room = MAX_FILES - this.state.drafts.length;
    const max = config.max_bytes ?? 0;
    const fits = files.slice(0, Math.max(room, 0)).filter((f) => !max || f.size <= max);
    const error: MessageKey | null =
      files.length > room ? 'files.tooMany' : fits.length < Math.min(files.length, room) ? 'files.tooLarge' : null;
    const added = fits.map((f) => ({ key: this.d.newId(), name: f.name, state: 'uploading' as const, raw: f }));
    this.set({ drafts: [...this.state.drafts, ...added.map(({ raw: _r, ...d }) => d)], error });
    for (const d of added) void this.upload(d.key, d.raw);
  }

  private async upload(key: string, raw: File) {
    try {
      const file = await this.api.upload(raw);
      this.patchDraft(key, { state: 'ready', file });
    } catch (e) {
      this.patchDraft(key, { state: 'failed' });
      this.fail(e);
    }
  }

  private patchDraft(key: string, patch: Partial<Draft>) {
    this.set({ drafts: this.state.drafts.map((d) => (d.key === key ? { ...d, ...patch } : d)) });
  }

  removeDraft(key: string) {
    this.set({ drafts: this.state.drafts.filter((d) => d.key !== key) });
  }

  /** A local address of a file of the conversation, read once with the visitor's token. */
  fileUrl(id: string): Promise<string> {
    let url = this.urls.get(id);
    if (!url) {
      url = this.api.content(id).then((b) => URL.createObjectURL(b));
      url.catch(() => this.urls.delete(id));
      this.urls.set(id, url);
    }
    return url;
  }

  private async deliver(
    id: string,
    body: string,
    files: ApiFile[],
    replyTo?: string,
    option?: { message_id: string; key: string },
  ) {
    try {
      const ids = files.map((f) => f.id);
      const sent = option
        ? await this.api.send(id, body, undefined, undefined, option)
        : replyTo
          ? await this.api.send(id, body, ids.length ? ids : undefined, replyTo)
          : ids.length
            ? await this.api.send(id, body, ids)
            : await this.api.send(id, body);
      if (!sent.message || !sent.conversation_id) {
        // The contact is blocked: the message is kept but goes nowhere; nothing is shown.
        this.patchMessage(id, { local: undefined });
        return;
      }
      const stored = fromApi(sent.message);
      this.known.add(stored.id);
      const others = this.state.messages.filter((x) => x.id !== id && x.id !== stored.id);
      const { config, visitor } = this.state;
      const askEmail = sent.ask_email && !!config?.email_collect && !visitor?.has_email;
      this.set({
        messages: [...others, stored].sort((a, b) => a.seq - b.seq),
        conversation: { id: sent.conversation_id, resolved: false },
        visitor: visitor ? { ...visitor, has_conversation: true } : visitor,
        askEmail: this.state.askEmail || askEmail,
      });
      this.maybeConnect();
    } catch (e) {
      this.patchMessage(id, { local: 'failed' });
      this.fail(e);
    }
  }

  private patchMessage(id: string, patch: Partial<Message>) {
    this.set({ messages: this.state.messages.map((m) => (m.id === id ? { ...m, ...patch } : m)) });
  }

  async loadOlder() {
    const first = this.state.messages.find((m) => !m.local);
    if (!first || !this.state.more) return;
    try {
      const t = await this.api.thread(first.seq);
      const older = t.messages.map(fromApi).filter((m) => !this.state.messages.some((x) => x.id === m.id));
      for (const m of older) this.known.add(m.id);
      this.set({ messages: [...older, ...this.state.messages], more: t.more });
    } catch (e) {
      this.fail(e);
    }
  }

  /** The visitor pressed a key in the composer. */
  typing() {
    if (this.state.blocked || !this.state.conversation || this.state.conversation.resolved) return;
    const now = Date.now();
    if (now - this.typingSentAt > TYPING_EVERY) {
      this.typingSentAt = now;
      void this.api.typing(true).catch(() => {});
    }
    if (this.typingStop) this.d.clearTimeout(this.typingStop);
    this.typingStop = this.d.setTimeout(() => this.stopTyping(), TYPING_IDLE);
  }

  private stopTyping() {
    if (this.typingStop) this.d.clearTimeout(this.typingStop);
    this.typingStop = null;
    if (this.typingSentAt === 0) return;
    this.typingSentAt = 0;
    void this.api.typing(false).catch(() => {});
  }

  async saveEmail(email: string) {
    const v = email.trim();
    if (!EMAIL.test(v)) {
      this.set({ fieldErrors: { email: 'prechat.invalid' } });
      return;
    }
    try {
      const visitor = await this.api.contact({ email: v }, false);
      this.set({ visitor, askEmail: false, emailSaved: v, fieldErrors: {} });
    } catch (e) {
      this.fail(e);
    }
  }

  skipEmail() {
    this.set({ askEmail: false });
  }

  /** Reacts to an agent's message; the same emoji again takes the reaction off (spec 0045). */
  async react(id: string, emoji: string) {
    const m = this.state.messages.find((x) => x.id === id);
    if (!m || m.local || m.from !== 'agent') return;
    const mine = m.reactions.find((r) => r.from === 'visitor')?.emoji ?? '';
    const next = mine === emoji ? '' : emoji;
    const others = m.reactions.filter((r) => r.from !== 'visitor');
    const reactions = next ? [...others, { emoji: next, from: 'visitor' as const }] : others;
    this.set({ messages: this.state.messages.map((x) => (x.id === id ? { ...x, reactions } : x)) });
    try {
      await this.api.react(id, next);
    } catch (e) {
      this.fail(e);
      void this.refresh();
    }
  }

  /**
   * Rates the survey of a message (spec 0079); the answer can change while the survey is open.
   * A closed survey shows as closed; any other failure keeps what the visitor had.
   */
  async answerSurvey(messageId: string, rating: number, comment: string): Promise<boolean> {
    const m = this.state.messages.find((x) => x.id === messageId);
    if (!m?.survey) return false;
    try {
      const survey = await this.api.answerSurvey(m.survey.id, rating, comment);
      this.set({ messages: this.state.messages.map((x) => (x.id === messageId ? { ...x, survey } : x)) });
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.code === 'survey_closed') {
        const survey = { ...m.survey, open: false };
        this.set({ messages: this.state.messages.map((x) => (x.id === messageId ? { ...x, survey } : x)) });
        return false;
      }
      this.fail(e);
      return false;
    }
  }

  async endConversation() {
    try {
      await this.api.resolve();
      const c = this.state.conversation;
      this.set({ conversation: c ? { ...c, resolved: true } : c, agentTyping: null });
    } catch (e) {
      this.fail(e);
    }
  }

  private async setUser(user: User) {
    try {
      const visitor = await this.api.identify(user);
      const before = this.state.visitor;
      this.set({ visitor, blocked: null });
      if (visitor.has_conversation && (!before?.verified || !before.has_conversation)) {
        await this.refresh();
        this.maybeConnect();
      }
    } catch (e) {
      this.fail(e);
    }
  }

  private async reset() {
    try {
      await this.api.revoke();
    } catch {
      // The token may have expired already: the page starts a new session anyway.
    }
    this.closeSocket();
    this.token = '';
    this.d.post({ v: 1, type: 'reset-done' });
  }

  private fail(e: unknown) {
    if (!(e instanceof ApiError)) {
      this.set({ error: 'error.generic' });
      return;
    }
    const file = FILE_ERRORS[e.code];
    if (file) {
      this.set({ error: file });
      return;
    }
    switch (e.code) {
      case 'session_invalid':
        this.d.post({ v: 1, type: 'expired' });
        return;
      case 'identity_required':
        this.set({ blocked: 'error.identity' });
        return;
      case 'origin_not_allowed':
      case 'widget_disabled':
        this.closeSocket();
        this.set({ blocked: 'error.unavailable' });
        return;
      case 'conversation_resolved': {
        const c = this.state.conversation;
        this.set({ conversation: c ? { ...c, resolved: true } : c });
        return;
      }
    }
    if (e.status === 422 && e.fields.length > 0) {
      const fieldErrors: Record<string, MessageKey> = {};
      for (const f of e.fields) fieldErrors[f.field] = f.code === 'required' ? 'prechat.required' : 'prechat.invalid';
      this.set({ fieldErrors });
      return;
    }
    this.set({ error: 'error.generic' });
  }

  /** Reads the conversation again; calls that arrive meanwhile run once more after it. */
  async refresh(): Promise<void> {
    if (this.refreshing) {
      this.refreshAgain = true;
      return this.refreshing;
    }
    this.refreshing = (async () => {
      do {
        this.refreshAgain = false;
        let t: ApiThread;
        try {
          t = await this.api.thread();
        } catch (e) {
          this.fail(e);
          return;
        }
        this.applyThread(t);
      } while (this.refreshAgain);
    })().finally(() => {
      this.refreshing = null;
    });
    return this.refreshing;
  }

  private applyThread(t: ApiThread) {
    const stored = t.messages.map(fromApi);
    const ids = new Set(stored.map((m) => m.id));
    const firstSeq = stored[0]?.seq ?? 0;
    // Keep older pages already loaded and the visitor's messages still on their way.
    const older = this.state.messages.filter((m) => !m.local && m.seq < firstSeq && !ids.has(m.id));
    const pending = this.state.messages.filter((m) => m.local && !ids.has(m.id));
    const initial = this.known.size === 0;
    for (const m of stored) {
      if (!this.known.has(m.id)) {
        this.known.add(m.id);
        if (!initial && m.from === 'agent') {
          this.d.post({ v: 1, type: 'message', message: { id: m.id, from: m.from, body: m.body } });
        }
      }
    }
    const agentWrote = stored.some((m) => m.from === 'agent' && m.seq > this.lastSeq());
    this.set({
      conversation: t.conversation ? { id: t.conversation.id, resolved: t.conversation.resolved } : null,
      messages: [...older, ...stored, ...pending],
      more: older.length > 0 ? this.state.more : t.more,
      seenSeq: Math.max(this.state.seenSeq, t.seen_seq),
      agentTyping: agentWrote ? null : this.state.agentTyping,
    });
  }

  private lastSeq(): number {
    let seq = 0;
    for (const m of this.state.messages) if (!m.local && m.seq > seq) seq = m.seq;
    return seq;
  }

  /** The visitor's socket opens once it has a contact: after a message, the form or identify. */
  private maybeConnect() {
    const v = this.state.visitor;
    if (this.socket || this.reconnect || !v || this.state.blocked) return;
    if (!(v.has_conversation || v.verified || v.has_name || v.has_email || v.has_phone)) return;
    this.socket = this.d.connect(
      this.key,
      this.token,
      (data) => this.onFrame(data),
      () => this.onSocketClosed(),
    );
  }

  private onSocketClosed() {
    this.socket = null;
    if (this.state.blocked) return;
    const wait = this.backoff;
    this.backoff = Math.min(this.backoff * 2, MAX_BACKOFF);
    this.reconnect = this.d.setTimeout(() => {
      this.reconnect = null;
      this.maybeConnect();
      void this.refresh(); // what arrived while the socket was down
    }, wait);
  }

  private closeSocket() {
    if (this.reconnect) this.d.clearTimeout(this.reconnect);
    this.reconnect = null;
    const s = this.socket;
    this.socket = null;
    s?.close();
  }

  /** An event of the visitor's socket: ids only, so the widget reads the conversation again. */
  onFrame(data: unknown) {
    if (typeof data !== 'object' || data === null) return;
    const f = data as { v?: unknown; type?: unknown; actor?: unknown; typing?: unknown };
    if (f.v !== 1) return;
    this.backoff = 1000;
    switch (f.type) {
      case 'conversation.typing': {
        if (f.actor !== 'agent') return;
        if (this.agentTypingTimer) this.d.clearTimeout(this.agentTypingTimer);
        if (f.typing === true) {
          const lastAgent = this.state.messages.filter((m) => m.from === 'agent' && m.senderName).at(-1);
          this.set({ agentTyping: lastAgent?.senderName ?? '' });
          this.agentTypingTimer = this.d.setTimeout(() => this.set({ agentTyping: null }), AGENT_TYPING_FOR);
        } else {
          this.set({ agentTyping: null });
        }
        return;
      }
      case 'message.created':
      case 'message.updated':
      case 'conversation.created':
      case 'conversation.updated':
      case 'resync':
        void this.refresh();
        return;
    }
  }

  /** Marks the agent's messages as seen while the visitor looks, and tells the page how many wait. */
  private afterChange() {
    const { open, messages, seenSeq } = this.state;
    let last = 0;
    let waiting = 0;
    for (const m of messages) {
      if (m.local || m.from !== 'agent') continue;
      if (m.seq > last) last = m.seq;
      if (m.seq > seenSeq) waiting++;
    }
    if (open && this.d.visible() && last > seenSeq) {
      this.state = { ...this.state, seenSeq: last };
      waiting = 0;
      void this.api.seen(last).catch(() => {});
    }
    if (waiting !== this.unread) {
      this.unread = waiting;
      this.d.post({ v: 1, type: 'unread', count: waiting });
    }
  }

  /** The tab came back to the front. */
  visibilityChanged() {
    this.afterChange();
  }
}
