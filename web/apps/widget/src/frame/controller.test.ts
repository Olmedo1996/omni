import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { PublicConfig, ToPage, VisitorState } from '../shared/protocol';
import { config, visitor } from '../test/fixtures';
import { type Api, ApiError, type ApiMessage, type ApiThread } from './api';
import { Controller, missingPrechat } from './controller';

function message(seq: number, from: 'agent' | 'visitor', body = `m${seq}`): ApiMessage {
  return {
    id: `id-${seq}`,
    seq,
    from,
    body,
    sender_name: from === 'agent' ? 'Ana' : null,
    status: 'sent',
    created_at: '2026-12-17T12:00:00Z',
  };
}

function thread(messages: ApiMessage[], seen = 0): ApiThread {
  return {
    conversation: { id: 'c1', status: 'open', resolved: false, last_seq: messages.at(-1)?.seq ?? 0 },
    messages,
    more: false,
    seen_seq: seen,
  };
}

function setup(opts: { visible?: boolean } = {}) {
  const api = {
    thread: vi.fn<Api['thread']>(async () => thread([])),
    send: vi.fn<Api['send']>(async (id, body) => ({
      message: { ...message(1, 'visitor', body), id: `stored-${id}` },
      conversation_id: 'c1',
      ask_email: false,
    })),
    contact: vi.fn<Api['contact']>(async () => ({ ...visitor, has_name: true, has_email: true })),
    identify: vi.fn<Api['identify']>(async () => ({ ...visitor, verified: true })),
    seen: vi.fn<Api['seen']>(async () => {}),
    typing: vi.fn<Api['typing']>(async () => {}),
    react: vi.fn<Api['react']>(async () => {}),
    answerSurvey: vi.fn<Api['answerSurvey']>(async (id, rating, comment) => ({
      id,
      open: true,
      expires_at: '2027-01-09T12:00:00Z',
      rating,
      comment,
    })),
    resolve: vi.fn<Api['resolve']>(async () => {}),
    revoke: vi.fn<Api['revoke']>(async () => {}),
    upload: vi.fn<Api['upload']>(async (f) => ({
      id: `file-${f.name}`,
      kind: 'document',
      filename: f.name,
      content_type: f.type,
      size: f.size,
    })),
    content: vi.fn<Api['content']>(async () => new Blob(['x'])),
  } satisfies Api;
  const posted: ToPage[] = [];
  const sockets: { key: string; token: string; frame: (d: unknown) => void; close: () => void; closed: boolean }[] = [];
  let n = 0;
  const c = new Controller({
    api: () => api,
    post: (m) => posted.push(m),
    connect: (key, token, frame, onClose) => {
      const s = { key, token, frame, close: onClose, closed: false };
      sockets.push(s);
      return {
        close() {
          s.closed = true;
        },
      };
    },
    newId: () => `local-${++n}`,
    visible: () => opts.visible ?? true,
    setTimeout: (fn, ms) => setTimeout(fn, ms),
    clearTimeout: (id) => clearTimeout(id as ReturnType<typeof setTimeout>),
    navigatorLanguage: 'en-US',
  });
  const init = async (c2: Partial<PublicConfig> = {}, v: Partial<VisitorState> = {}) => {
    c.receive({
      v: 1,
      type: 'init',
      key: 'key-1',
      token: 'tok-1',
      config: { ...config, ...c2 },
      visitor: { ...visitor, ...v },
    });
    await vi.waitFor(() => expect(c.state.screen).not.toBe('waiting'));
  };
  return { c, api, posted, sockets, init };
}

describe('Controller', () => {
  beforeEach(() => vi.useRealTimers());

  it('starts at home for a new visitor and in the chat when one is open', async () => {
    const a = setup();
    await a.init();
    expect(a.c.state.screen).toBe('home');
    expect(a.c.state.locale).toBe('es');
    expect(a.sockets).toHaveLength(0);

    const b = setup();
    b.api.thread.mockResolvedValue(thread([message(1, 'visitor'), message(2, 'agent')], 2));
    await b.init({}, { has_conversation: true });
    await vi.waitFor(() => expect(b.sockets).toHaveLength(1));
    expect(b.c.state.messages).toHaveLength(2);
    expect(b.c.state.screen).toBe('chat');
    expect(b.sockets[0]?.token).toBe('tok-1');
  });

  it('asks the form first only for the fields it needs', async () => {
    const withForm = { ...config, prechat: { ...config.prechat, enabled: true } };
    expect(missingPrechat(withForm, visitor)).toEqual(['name', 'email']);
    expect(missingPrechat(withForm, { ...visitor, has_email: true })).toEqual(['name']);
    expect(missingPrechat(withForm, { ...visitor, has_conversation: true })).toEqual([]);

    const { c, api, init } = setup();
    await init({ prechat: withForm.prechat });
    c.start();
    expect(c.state.screen).toBe('prechat');
    await c.submitPrechat({ name: 'Ana', email: 'no' });
    expect(c.state.fieldErrors).toEqual({ email: 'prechat.invalid' });
    expect(api.contact).not.toHaveBeenCalled();
    await c.submitPrechat({ name: '', email: 'ana@example.com' });
    expect(api.contact).toHaveBeenCalledWith({ name: '', email: 'ana@example.com' }, true);
    expect(c.state.screen).toBe('chat');
  });

  it('shows a message at once, then the stored one, and opens the socket', async () => {
    const { c, api, sockets, init } = setup();
    await init();
    c.start();
    const sending = c.send('  hola  ');
    expect(c.state.messages[0]).toMatchObject({ body: 'hola', local: 'sending' });
    await sending;
    expect(api.send).toHaveBeenCalledWith('local-1', 'hola');
    expect(c.state.messages).toEqual([expect.objectContaining({ id: 'stored-local-1', body: 'hola' })]);
    expect(c.state.messages[0]?.local).toBeUndefined();
    expect(c.state.conversation).toEqual({ id: 'c1', resolved: false });
    expect(sockets).toHaveLength(1);
  });

  it('reacts to an agent message at once, and the same emoji takes it off (spec 0045)', async () => {
    const { c, api, init } = setup();
    api.thread.mockResolvedValue(
      thread([{ ...message(1, 'visitor'), reactions: [{ emoji: '👍', from: 'agent' }] }, message(2, 'agent')]),
    );
    await init({}, { has_conversation: true });
    await vi.waitFor(() => expect(c.state.messages).toHaveLength(2));
    expect(c.state.messages[0]?.reactions).toEqual([{ emoji: '👍', from: 'agent' }]);

    await c.react('id-1', '❤️');
    expect(api.react).not.toHaveBeenCalled();

    await c.react('id-2', '❤️');
    expect(api.react).toHaveBeenLastCalledWith('id-2', '❤️');
    expect(c.state.messages[1]?.reactions).toEqual([{ emoji: '❤️', from: 'visitor' }]);
    await c.react('id-2', '❤️');
    expect(api.react).toHaveBeenLastCalledWith('id-2', '');
    expect(c.state.messages[1]?.reactions).toEqual([]);
  });

  it('keeps the survey answer and marks a closed survey closed (spec 0079)', async () => {
    const { c, api, init } = setup();
    const survey = { id: 's1', open: true, expires_at: '2027-01-09T12:00:00Z', rating: null, comment: '' };
    api.thread.mockResolvedValue(thread([{ ...message(1, 'agent'), survey }]));
    await init({}, { has_conversation: true });
    await vi.waitFor(() => expect(c.state.messages).toHaveLength(1));
    expect(await c.answerSurvey('id-1', 3, 'ok')).toBe(true);
    expect(api.answerSurvey).toHaveBeenLastCalledWith('s1', 3, 'ok');
    expect(c.state.messages[0]?.survey).toMatchObject({ rating: 3, comment: 'ok', open: true });

    api.answerSurvey.mockRejectedValueOnce(new ApiError(409, 'survey_closed'));
    expect(await c.answerSurvey('id-1', 5, 'ok')).toBe(false);
    expect(c.state.messages[0]?.survey).toMatchObject({ rating: 3, open: false });
  });

  it('marks a failed message and retries it with the same id', async () => {
    const { c, api, init } = setup();
    await init();
    api.send.mockRejectedValueOnce(new TypeError('offline'));
    await c.send('hola');
    expect(c.state.messages[0]).toMatchObject({ id: 'local-1', local: 'failed' });
    await c.retry('local-1');
    expect(api.send).toHaveBeenLastCalledWith('local-1', 'hola');
    expect(c.state.messages[0]?.local).toBeUndefined();
  });

  it('asks the page for a new session when the token expired, then sends again', async () => {
    const { c, api, posted, init } = setup();
    await init();
    api.send.mockRejectedValueOnce(new ApiError(401, 'session_invalid'));
    await c.send('hola');
    expect(posted).toContainEqual({ v: 1, type: 'expired' });
    c.receive({ v: 1, type: 'init', key: 'key-1', token: 'tok-2', config, visitor });
    await vi.waitFor(() => expect(c.state.messages[0]?.local).toBeUndefined());
    expect(api.send).toHaveBeenCalledTimes(2);
  });

  it('blocks writing until the site identifies the visitor when identity is required', async () => {
    const { c, api, init } = setup();
    await init({ hmac_required: true });
    expect(c.state.blocked).toBe('error.identity');
    await c.send('hola');
    expect(api.send).not.toHaveBeenCalled();
    c.receive({ v: 1, type: 'set-user', user: { identifier: 'u1', identifierHash: 'h' } });
    await vi.waitFor(() => expect(c.state.blocked).toBeNull());
    expect(api.identify).toHaveBeenCalledWith({ identifier: 'u1', identifierHash: 'h' });
  });

  it('counts unread agent messages while closed and marks them seen when open', async () => {
    const { c, api, posted, sockets, init } = setup();
    api.thread.mockResolvedValue(thread([message(1, 'visitor')]));
    await init({}, { has_conversation: true });
    await vi.waitFor(() => expect(sockets).toHaveLength(1));

    api.thread.mockResolvedValue(thread([message(1, 'visitor'), message(2, 'agent', 'Sí')]));
    sockets[0]?.frame({ v: 1, type: 'message.created', conversation_id: 'c1', seq: 2 });
    await vi.waitFor(() => expect(c.state.messages).toHaveLength(2));
    expect(posted).toContainEqual({ v: 1, type: 'unread', count: 1 });
    expect(posted).toContainEqual({ v: 1, type: 'message', message: { id: 'id-2', from: 'agent', body: 'Sí' } });
    expect(api.seen).not.toHaveBeenCalled();

    c.receive({ v: 1, type: 'open' });
    expect(api.seen).toHaveBeenCalledWith(2);
    expect(posted.at(-1)).toEqual({ v: 1, type: 'unread', count: 0 });
  });

  it('shows the agent typing and ignores frames of another version', async () => {
    vi.useFakeTimers();
    const { c, api, sockets, init } = setup();
    api.thread.mockResolvedValue(thread([message(1, 'agent')]));
    await init({}, { has_conversation: true });
    await vi.waitFor(() => expect(sockets).toHaveLength(1));
    sockets[0]?.frame({ v: 2, type: 'conversation.typing', actor: 'agent', typing: true });
    expect(c.state.agentTyping).toBeNull();
    sockets[0]?.frame({ v: 1, type: 'conversation.typing', actor: 'agent', typing: true });
    expect(c.state.agentTyping).toBe('Ana');
    vi.advanceTimersByTime(8000);
    expect(c.state.agentTyping).toBeNull();
  });

  it('reconnects the socket with a growing wait and reads what it missed', async () => {
    vi.useFakeTimers();
    const { api, sockets, init } = setup();
    await init({}, { has_conversation: true });
    await vi.waitFor(() => expect(sockets).toHaveLength(1));
    api.thread.mockClear();
    sockets[0]?.close();
    vi.advanceTimersByTime(999);
    expect(sockets).toHaveLength(1);
    vi.advanceTimersByTime(1);
    expect(sockets).toHaveLength(2);
    expect(api.thread).toHaveBeenCalled();
    sockets[1]?.close();
    vi.advanceTimersByTime(1999);
    expect(sockets).toHaveLength(2);
    vi.advanceTimersByTime(1);
    expect(sockets).toHaveLength(3);
  });

  it('asks for the email once after the first message', async () => {
    const { c, api, init } = setup();
    await init();
    api.send.mockResolvedValueOnce({ message: message(1, 'visitor'), conversation_id: 'c1', ask_email: true });
    await c.send('hola');
    expect(c.state.askEmail).toBe(true);
    await c.saveEmail('ana@example.com');
    expect(api.contact).toHaveBeenCalledWith({ email: 'ana@example.com' }, false);
    expect(c.state.askEmail).toBe(false);
    expect(c.state.emailSaved).toBe('ana@example.com');
  });

  it('ends the conversation and resets the session', async () => {
    const { c, api, posted, sockets, init } = setup();
    api.thread.mockResolvedValue(thread([message(1, 'visitor')]));
    await init({}, { has_conversation: true });
    await vi.waitFor(() => expect(c.state.conversation).not.toBeNull());
    await c.endConversation();
    expect(c.state.conversation?.resolved).toBe(true);

    c.receive({ v: 1, type: 'reset' });
    await vi.waitFor(() => expect(posted).toContainEqual({ v: 1, type: 'reset-done' }));
    expect(api.revoke).toHaveBeenCalled();
    expect(sockets[0]?.closed).toBe(true);
  });

  it('uploads the files the visitor attaches and sends them with the message (spec 0029)', async () => {
    const { c, api, init } = setup();
    await init({ allow_attachments: true, max_bytes: 10, accepted_kinds: ['document'] });
    c.attach([new File(['12345'], 'a.pdf', { type: 'application/pdf' }), new File(['12345678901'], 'big.pdf')]);
    expect(c.state.error).toBe('files.tooLarge');
    expect(c.state.drafts.map((d) => [d.name, d.state])).toEqual([['a.pdf', 'uploading']]);
    await c.send('');
    expect(api.send).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(c.state.drafts[0]?.state).toBe('ready'));
    await c.send('');
    expect(api.send).toHaveBeenCalledWith('local-2', '', ['file-a.pdf']);
    expect(c.state.drafts).toEqual([]);
  });

  it('quotes a message, sends it with the quote, and shows edited and deleted messages (spec 0055)', async () => {
    const { c, api, init } = setup();
    api.thread.mockResolvedValue(
      thread([
        { ...message(1, 'agent', 'Sale mañana'), edited: true },
        { ...message(2, 'agent', ''), deleted: true },
      ]),
    );
    await init({}, { has_conversation: true });
    await vi.waitFor(() => expect(c.state.messages).toHaveLength(2));
    expect(c.state.messages.map((m) => [m.edited, m.deleted])).toEqual([
      [true, false],
      [false, true],
    ]);
    c.quote('id-2');
    expect(c.state.replyTo).toBeNull();
    c.quote('id-1');
    expect(c.state.replyTo?.id).toBe('id-1');
    await c.send('¿A qué hora?');
    expect(api.send).toHaveBeenCalledWith('local-1', '¿A qué hora?', undefined, 'id-1');
    expect(c.state.replyTo).toBeNull();
  });

  it('answers an option with its title and marks it chosen (spec 0062)', async () => {
    const { c, api, init } = setup();
    api.thread.mockResolvedValue(
      thread([
        {
          ...message(1, 'agent', '¿Con qué te ayudamos?'),
          options: [
            { key: '1', title: 'Ventas' },
            { key: '2', title: 'Pagos', description: 'Facturas y cobros' },
          ],
          chosen_key: null,
        },
      ]),
    );
    await init({}, { has_conversation: true });
    await vi.waitFor(() => expect(c.state.messages).toHaveLength(1));
    expect(c.state.messages[0]?.options).toHaveLength(2);
    await c.choose('id-1', '9');
    expect(api.send).not.toHaveBeenCalled();
    await c.choose('id-1', '2');
    expect(api.send).toHaveBeenCalledWith('local-1', 'Pagos', undefined, undefined, { message_id: 'id-1', key: '2' });
    expect(c.state.messages.find((m) => m.id === 'id-1')?.chosenKey).toBe('2');
    expect(c.state.messages.at(-1)?.body).toBe('Pagos');
  });

  it('takes no files when the widget does not allow them, and says so when the server refuses', async () => {
    const { c, api, init } = setup();
    await init();
    c.attach([new File(['1'], 'a.pdf')]);
    expect(api.upload).not.toHaveBeenCalled();

    await init({ allow_attachments: true, accepted_kinds: ['image'] });
    api.upload.mockRejectedValueOnce(new ApiError(403, 'attachments_disabled'));
    c.attach([new File(['1'], 'a.png')]);
    await vi.waitFor(() => expect(c.state.error).toBe('files.disabled'));
    expect(c.state.drafts[0]?.state).toBe('failed');
  });
});
