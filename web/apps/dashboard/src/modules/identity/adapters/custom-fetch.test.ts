import { customFetch, readCsrfToken, setExpectedTenant } from '@omni/api-client/custom-fetch';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

// The single place that adds credentials and X-CSRF-Token (spec 0003 §9).
describe('readCsrfToken', () => {
  it('reads the production and the development cookie', () => {
    expect(readCsrfToken('a=1; __Host-omni_csrf=tok%3D; b=2')).toBe('tok=');
    expect(readCsrfToken('omni_csrf=dev')).toBe('dev');
  });

  it('is null without the cookie', () => {
    expect(readCsrfToken('')).toBeNull();
    expect(readCsrfToken('omni_csrf_other=x')).toBeNull();
  });
});

describe('customFetch', () => {
  const server = setupServer();
  const seen: { method: string; csrf: string | null }[] = [];
  beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
  afterEach(() => {
    server.resetHandlers();
    seen.length = 0;
    // biome-ignore lint/suspicious/noDocumentCookie: tests set the CSRF cookie the backend would set.
    document.cookie = 'omni_csrf=; max-age=0';
  });
  afterAll(() => server.close());

  const record = ({ request }: { request: Request }) => {
    seen.push({ method: request.method, csrf: request.headers.get('X-CSRF-Token') });
    return HttpResponse.json({ ok: true });
  };

  it('sends X-CSRF-Token only on methods that change data', async () => {
    server.use(http.all('*/api/v1/x', record));
    // biome-ignore lint/suspicious/noDocumentCookie: see above.
    document.cookie = 'omni_csrf=abc';
    await customFetch('/api/v1/x');
    await customFetch('/api/v1/x', { method: 'POST' });
    await customFetch('/api/v1/x', { method: 'delete' });
    expect(seen).toEqual([
      { method: 'GET', csrf: null },
      { method: 'POST', csrf: 'abc' },
      { method: 'DELETE', csrf: 'abc' },
    ]);
  });

  it('returns status, parsed body and headers; empty bodies are undefined', async () => {
    server.use(
      http.get('*/api/v1/x', () => HttpResponse.json({ a: 1 }, { status: 201, headers: { 'Retry-After': '3' } })),
      http.post('*/api/v1/y', () => new HttpResponse(null, { status: 204 })),
    );
    const a = await customFetch<{ data: unknown; status: number; headers: Headers }>('/api/v1/x');
    expect(a.status).toBe(201);
    expect(a.data).toEqual({ a: 1 });
    expect(a.headers.get('Retry-After')).toBe('3');
    const b = await customFetch<{ data: unknown; status: number }>('/api/v1/y', { method: 'POST' });
    expect(b).toMatchObject({ status: 204, data: undefined });
  });

  it('sends X-Omni-Tenant with the company the tab believes is active, on every method', async () => {
    const tenants: (string | null)[] = [];
    server.use(
      http.all('*/api/v1/x', ({ request }) => {
        tenants.push(request.headers.get('X-Omni-Tenant'));
        return HttpResponse.json({});
      }),
    );
    await customFetch('/api/v1/x');
    setExpectedTenant('t-1');
    await customFetch('/api/v1/x');
    await customFetch('/api/v1/x', { method: 'PATCH' });
    setExpectedTenant(null);
    await customFetch('/api/v1/x');
    expect(tenants).toEqual([null, 't-1', 't-1', null]);
  });

  // Spec 0006 §7: the language the interface shows, which new accounts and emails then speak.
  it('sends <html lang> as Accept-Language', async () => {
    const languages: (string | null)[] = [];
    server.use(
      http.all('*/api/v1/x', ({ request }) => {
        languages.push(request.headers.get('Accept-Language'));
        return HttpResponse.json({});
      }),
    );
    await customFetch('/api/v1/x');
    document.documentElement.lang = 'en';
    await customFetch('/api/v1/x', { method: 'POST' });
    expect(languages).toEqual(['es', 'en']);
  });
});
