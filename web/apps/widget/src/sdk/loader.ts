// The script a site loads (sdk.js, spec 0028 §7): it opens the visitor's session, draws the
// bubble and holds the widget's iframe. It is the only code that runs in the site's page, so it
// stays small (5 KB gzip budget) and touches nothing of the page but its own shadow root.

import { textOn } from '../shared/color';
import { originOf, PROTOCOL_VERSION, readToPage, type Session, type ToFrame, type User } from '../shared/protocol';
import { css } from './style';

export interface InitOptions {
  key: string;
  locale?: string;
  position?: 'left' | 'right';
  hideBubble?: boolean;
}

export type OmniEvent = 'ready' | 'open' | 'close' | 'unread' | 'message';

export interface Omni {
  init(options: InitOptions): void;
  open(): void;
  close(): void;
  toggle(): void;
  setUser(user: User): void;
  setLocale(locale: string): void;
  reset(): void;
  on(event: OmniEvent, fn: (payload?: unknown) => void): void;
}

type FrameMessage = ToFrame extends infer M ? (M extends { v: 1 } ? Omit<M, 'v'> : never) : never;

const labels = {
  es: { open: 'Abrir chat', close: 'Cerrar chat', frame: 'Chat', unread: 'mensajes sin leer' },
  en: { open: 'Open chat', close: 'Close chat', frame: 'Chat', unread: 'unread messages' },
};

const chatIcon =
  '<svg viewBox="0 0 24 24" width="26" height="26" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a8 8 0 0 1-11.6 7.1L4 20l1-4.6A8 8 0 1 1 21 12z"/></svg>';
const closeIcon =
  '<svg viewBox="0 0 24 24" width="24" height="24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"/></svg>';

export function createOmni(win: Window, scriptSrc: string): Omni {
  const doc = win.document;
  const origin = originOf(scriptSrc) ?? '';
  const handlers: Partial<Record<OmniEvent, ((payload?: unknown) => void)[]>> = {};
  const pending: FrameMessage[] = [];
  let options: InitOptions | null = null;
  let session: Session | null = null;
  let token = '';
  let frame: HTMLIFrameElement | null = null;
  let panel: HTMLElement | null = null;
  let bubble: HTMLButtonElement | null = null;
  let badge: HTMLElement | null = null;
  let ready = false;
  let isOpen = false;
  let wantOpen = false; // open() called before the session answered

  const emit = (event: OmniEvent, payload?: unknown) => {
    for (const fn of handlers[event] ?? []) {
      try {
        fn(payload);
      } catch {
        // A handler of the site must not break the widget.
      }
    }
  };
  const storageKey = () => `omni_widget_${options?.key ?? ''}`;
  const stored = () => {
    try {
      return win.localStorage.getItem(storageKey()) ?? '';
    } catch {
      return '';
    }
  };
  const store = (value: string) => {
    try {
      if (value) win.localStorage.setItem(storageKey(), value);
      else win.localStorage.removeItem(storageKey());
    } catch {
      // Storage may be off; the visitor then gets a new session on each page.
    }
  };
  const lang = () => {
    const l = (options?.locale ?? session?.config.locale ?? win.navigator.language ?? 'es').slice(0, 2);
    return l === 'en' ? labels.en : labels.es;
  };

  const post = (m: FrameMessage) => {
    if (!ready || !frame?.contentWindow) {
      pending.push(m);
      return;
    }
    frame.contentWindow.postMessage({ ...m, v: PROTOCOL_VERSION }, origin);
  };

  const sendInit = () => {
    if (!session || !options || !frame?.contentWindow) return;
    const m: ToFrame = {
      v: 1,
      type: 'init',
      key: options.key,
      token,
      config: session.config,
      visitor: session.visitor,
      page_url: win.location.href,
    };
    if (options.locale) m.locale = options.locale;
    frame.contentWindow.postMessage(m, origin);
  };

  async function openSession(withToken: string): Promise<boolean> {
    if (!options) return false;
    const res = await fetch(`${origin}/widget/v1/session`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Omni-Widget': options.key },
      body: JSON.stringify({ token: withToken, page_url: win.location.href, locale: options.locale ?? '' }),
    });
    if (res.status !== 200) return false; // 204: a crawler; 4xx: not on this site
    session = (await res.json()) as Session;
    token = session.token ?? withToken;
    store(token);
    return true;
  }

  const setUnread = (count: number) => {
    if (!badge) return;
    badge.textContent = count > 9 ? '9+' : String(count);
    badge.hidden = count === 0 || isOpen;
    badge.setAttribute('aria-label', `${count} ${lang().unread}`);
  };

  const setOpen = (value: boolean) => {
    if (!panel) {
      wantOpen = value;
      return;
    }
    if (value === isOpen) return;
    isOpen = value;
    panel.classList.toggle('open', value);
    panel.setAttribute('aria-hidden', String(!value));
    if (bubble) {
      bubble.innerHTML = value ? closeIcon : chatIcon;
      bubble.setAttribute('aria-expanded', String(value));
      bubble.setAttribute('aria-label', value ? lang().close : lang().open);
      bubble.classList.toggle('open', value);
    }
    if (badge && value) badge.hidden = true;
    post({ type: value ? 'open' : 'close' });
    if (value) frame?.focus();
    else bubble?.focus();
    emit(value ? 'open' : 'close');
  };

  const onMessage = (event: MessageEvent) => {
    if (!frame || event.source !== frame.contentWindow || event.origin !== origin) return;
    const m = readToPage(event.data);
    if (!m) return;
    switch (m.type) {
      case 'ready':
        ready = true;
        sendInit();
        for (const p of pending.splice(0)) post(p);
        emit('ready');
        break;
      case 'close':
        setOpen(false);
        break;
      case 'unread':
        setUnread(m.count);
        emit('unread', m.count);
        break;
      case 'message':
        emit('message', m.message);
        break;
      case 'expired':
        void openSession(token).then((ok) => ok && sendInit());
        break;
      case 'reset-done':
        store('');
        token = '';
        void openSession('').then((ok) => ok && sendInit());
        break;
    }
  };

  function mount(opts: InitOptions, s: Session) {
    const position = opts.position ?? s.config.position;
    const host = doc.createElement('div');
    host.setAttribute('data-omni-widget', '');
    const root = host.attachShadow({ mode: 'closed' });
    const style = doc.createElement('style');
    style.textContent = css(s.config.color, textOn(s.config.color), position);
    root.append(style);

    panel = doc.createElement('div');
    panel.className = 'p';
    panel.setAttribute('aria-hidden', 'true');
    frame = doc.createElement('iframe');
    frame.title = lang().frame;
    frame.src = `${origin}/widget/frame?key=${encodeURIComponent(opts.key)}&parent=${encodeURIComponent(win.location.origin)}`;
    panel.append(frame);
    root.append(panel);

    if (!opts.hideBubble) {
      bubble = doc.createElement('button');
      bubble.type = 'button';
      bubble.className = 'b';
      bubble.innerHTML = chatIcon;
      bubble.setAttribute('aria-label', lang().open);
      bubble.setAttribute('aria-expanded', 'false');
      bubble.addEventListener('click', () => setOpen(!isOpen));
      badge = doc.createElement('span');
      badge.className = 'n';
      badge.hidden = true;
      root.append(bubble, badge);
    }
    win.addEventListener('message', onMessage);
    doc.body.append(host);
    if (wantOpen) setOpen(true);
  }

  return {
    init(opts) {
      if (options || !origin || typeof opts?.key !== 'string') return;
      options = opts;
      void openSession(stored()).then((ok) => {
        if (ok && session) mount(opts, session);
      });
    },
    open: () => setOpen(true),
    close: () => setOpen(false),
    toggle: () => setOpen(!isOpen),
    setUser: (user) => post({ type: 'set-user', user }),
    setLocale: (locale) => post({ type: 'set-locale', locale }),
    reset: () => post({ type: 'reset' }),
    on(event, fn) {
      if (typeof fn !== 'function') return;
      handlers[event] ??= [];
      handlers[event].push(fn);
    },
  };
}
