import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { session } from '../test/fixtures';
import { createOmni } from './loader';

const origin = 'https://widget.example.test';
const src = `${origin}/widget/sdk.js`;

function respond(status: number, body?: unknown) {
  return vi.fn(async () =>
    status === 200
      ? new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
      : new Response(null, { status }),
  );
}

// The loader draws into a closed shadow root; the test keeps a handle on it.
let roots: ShadowRoot[] = [];
beforeEach(() => {
  roots = [];
  const attach = HTMLElement.prototype.attachShadow;
  vi.spyOn(HTMLElement.prototype, 'attachShadow').mockImplementation(function (this: HTMLElement, init) {
    const root = attach.call(this, init);
    roots.push(root);
    return root;
  });
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  for (const el of document.querySelectorAll('[data-omni-widget]')) el.remove();
});

async function mounted(fetchMock = respond(200, session)) {
  vi.stubGlobal('fetch', fetchMock);
  const omni = createOmni(window, src);
  return { omni, fetchMock };
}

const frameOf = () => roots[0]?.querySelector('iframe') as HTMLIFrameElement;
const fromFrame = (data: unknown, source: MessageEventSource | null = frameOf().contentWindow, from = origin) =>
  window.dispatchEvent(new MessageEvent('message', { data, origin: from, source }));

describe('sdk loader', () => {
  it('opens a session with the key, keeps the token for this site and draws the widget', async () => {
    localStorage.setItem('omni_widget_key-1', 'old-token');
    const { omni, fetchMock } = await mounted();
    omni.init({ key: 'key-1' });
    await vi.waitFor(() => expect(document.querySelector('[data-omni-widget]')).not.toBeNull());

    const [url, req] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe(`${origin}/widget/v1/session`);
    expect((req.headers as Record<string, string>)['X-Omni-Widget']).toBe('key-1');
    expect(JSON.parse(req.body as string)).toMatchObject({ token: 'old-token' });
    expect(localStorage.getItem('omni_widget_key-1')).toBe('tok-1');

    const frame = frameOf();
    expect(frame.src).toBe(`${origin}/widget/frame?key=key-1&parent=${encodeURIComponent(window.location.origin)}`);
    expect(roots[0]?.querySelector('button')).toHaveAttribute('aria-label', 'Abrir chat');
  });

  it('draws nothing when the server does not open a session', async () => {
    const { omni } = await mounted(respond(204));
    omni.init({ key: 'key-1' });
    await new Promise((r) => setTimeout(r, 10));
    expect(document.querySelector('[data-omni-widget]')).toBeNull();
    expect(localStorage.getItem('omni_widget_key-1')).toBeNull();
  });

  it('hands the session to the frame once it is ready and only listens to that frame', async () => {
    const { omni } = await mounted();
    omni.init({ key: 'key-1', locale: 'en' });
    await vi.waitFor(() => expect(frameOf()).toBeTruthy());
    const target = frameOf().contentWindow as Window;
    const posted = vi.spyOn(target, 'postMessage');
    const unread = vi.fn();
    omni.on('unread', unread);
    omni.setLocale('en'); // queued until the frame is ready

    fromFrame({ v: 1, type: 'ready' }, window); // not the frame
    fromFrame({ v: 1, type: 'ready' }, target, 'https://evil.example'); // wrong origin
    expect(posted).not.toHaveBeenCalled();

    fromFrame({ v: 1, type: 'ready' });
    expect(posted).toHaveBeenNthCalledWith(
      1,
      expect.objectContaining({ v: 1, type: 'init', key: 'key-1', token: 'tok-1', locale: 'en' }),
      origin,
    );
    expect(posted).toHaveBeenNthCalledWith(2, { v: 1, type: 'set-locale', locale: 'en' }, origin);

    fromFrame({ v: 1, type: 'unread', count: 3 });
    expect(unread).toHaveBeenCalledWith(3);
    const badge = roots[0]?.querySelector('.n') as HTMLElement;
    expect(badge.textContent).toBe('3');
    expect(badge.hidden).toBe(false);

    omni.open();
    expect(roots[0]?.querySelector('.p')).toHaveClass('open');
    expect(badge.hidden).toBe(true);
    expect(posted).toHaveBeenLastCalledWith({ v: 1, type: 'open' }, origin);
    fromFrame({ v: 1, type: 'close' });
    expect(roots[0]?.querySelector('.p')).not.toHaveClass('open');
  });

  it('opens a new session on reset and forgets the old token', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify(session), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ ...session, token: 'tok-2' }), { status: 200 }));
    const { omni } = await mounted(fetchMock);
    omni.init({ key: 'key-1' });
    await vi.waitFor(() => expect(frameOf()).toBeTruthy());
    fromFrame({ v: 1, type: 'ready' });

    fromFrame({ v: 1, type: 'reset-done' });
    await vi.waitFor(() => expect(localStorage.getItem('omni_widget_key-1')).toBe('tok-2'));
    expect(JSON.parse((fetchMock.mock.calls[1] as [string, RequestInit])[1].body as string)).toMatchObject({
      token: '',
    });
  });

  it('opens the panel when open() is called before the session answers', async () => {
    vi.stubGlobal('fetch', respond(200, session));
    const calls: string[] = [];
    const omni = createOmni(window, src);
    const q: [string, unknown[]][] = [
      ['on', ['ready', () => calls.push('ready')]],
      ['init', [{ key: 'key-1' }]],
      ['open', []],
    ];
    for (const [m, a] of q) (omni as unknown as Record<string, (...x: unknown[]) => void>)[m]?.(...a);
    await vi.waitFor(() => expect(roots[0]?.querySelector('.p')).toHaveClass('open'));
    fromFrame({ v: 1, type: 'ready' });
    expect(calls).toEqual(['ready']);
  });

  it('refuses a script loaded from a non-web address', () => {
    const fetchMock = respond(200, session);
    vi.stubGlobal('fetch', fetchMock);
    createOmni(window, 'javascript:alert(1)').init({ key: 'key-1' });
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
