import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';
import { ApiError, createApi } from './api';

const base = 'https://widget.example.test';
const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const api = createApi(base, () => ({ key: 'key-1', token: 'tok-1', pageUrl: 'https://shop.example.com/cart' }));

describe('widget api', () => {
  it('sends the key and the token in headers and the page with each message', async () => {
    let seen: { headers: Record<string, string | null>; body: unknown } | null = null;
    server.use(
      http.post(`${base}/widget/v1/messages`, async ({ request }) => {
        seen = {
          headers: {
            key: request.headers.get('X-Omni-Widget'),
            auth: request.headers.get('Authorization'),
            cookie: request.headers.get('Cookie'),
          },
          body: await request.json(),
        };
        return HttpResponse.json({ message: null, conversation_id: 'c1', ask_email: true }, { status: 201 });
      }),
    );
    const sent = await api.send('11111111-1111-4111-8111-111111111111', 'hola');
    expect(sent.ask_email).toBe(true);
    expect(seen).toEqual({
      headers: { key: 'key-1', auth: 'Bearer tok-1', cookie: null },
      body: {
        client_message_id: '11111111-1111-4111-8111-111111111111',
        body: 'hola',
        page_url: 'https://shop.example.com/cart',
      },
    });
  });

  it('asks for older messages by sequence and reads a 204 as done', async () => {
    let url = '';
    server.use(
      http.get(`${base}/widget/v1/conversation`, ({ request }) => {
        url = request.url;
        return HttpResponse.json({ conversation: null, messages: [], more: false, seen_seq: 0 });
      }),
      http.post(`${base}/widget/v1/seen`, () => new HttpResponse(null, { status: 204 })),
    );
    await api.thread(40);
    expect(new URL(url).searchParams.get('before')).toBe('40');
    await expect(api.seen(3)).resolves.toBeUndefined();
  });

  it('turns a problem response into an error with its code and fields', async () => {
    server.use(
      http.patch(`${base}/widget/v1/contact`, () =>
        HttpResponse.json(
          { status: 422, code: 'validation_failed', errors: [{ field: 'email', code: 'invalid' }] },
          { status: 422 },
        ),
      ),
      http.post(`${base}/widget/v1/typing`, () => new HttpResponse('oops', { status: 500 })),
    );
    const err = await api.contact({ email: 'no' }, true).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({
      status: 422,
      code: 'validation_failed',
      fields: [{ field: 'email', code: 'invalid' }],
    });
    await expect(api.typing(true)).rejects.toMatchObject({ status: 500, code: '' });
  });
});
