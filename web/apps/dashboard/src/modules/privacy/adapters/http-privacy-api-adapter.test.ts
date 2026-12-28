import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { PrivacyInvalidPatternError, PrivacyReviewRunningError, PrivacyVersionConflictError } from '../domain/errors';
import { HttpPrivacyApiAdapter } from './http-privacy-api-adapter';

function problem(status: number, code: string, extra: Record<string, unknown> = {}) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r', ...extra },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('HttpPrivacyApiAdapter (spec 0066)', () => {
  const api = new HttpPrivacyApiAdapter();

  it('reads the rules and drops unknown ones', async () => {
    server.use(
      http.get('*/api/v1/privacy/settings', () =>
        HttpResponse.json({
          rules: ['card', 'dni'],
          custom: [{ id: 'r1', name: 'Pedido', pattern: 'PED-\\d{6}' }],
          version: 2,
        }),
      ),
    );
    await expect(api.get()).resolves.toEqual({
      rules: ['card'],
      custom: [{ id: 'r1', name: 'Pedido', pattern: 'PED-\\d{6}' }],
      version: 2,
    });
  });

  it('saves without an id for new rules and maps the errors', async () => {
    let sent: unknown;
    server.use(
      http.put('*/api/v1/privacy/settings', async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({ rules: ['card'], custom: [{ id: 'n1', name: 'Pedido', pattern: 'x' }], version: 1 });
      }),
    );
    const saved = await api.save({ rules: ['card'], custom: [{ id: '', name: ' Pedido ', pattern: 'x' }], version: 0 });
    expect(sent).toEqual({ rules: ['card'], custom: [{ name: 'Pedido', pattern: 'x' }], version: 0 });
    expect(saved.custom[0]?.id).toBe('n1');

    server.use(http.put('*/api/v1/privacy/settings', () => problem(409, 'version_conflict')));
    await expect(api.save({ rules: [], custom: [], version: 0 })).rejects.toBeInstanceOf(PrivacyVersionConflictError);

    server.use(
      http.put('*/api/v1/privacy/settings', () =>
        problem(422, 'validation_failed', { errors: [{ field: 'custom.1.pattern', code: 'invalid_pattern' }] }),
      ),
    );
    const err = await api.save({ rules: [], custom: [], version: 0 }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(PrivacyInvalidPatternError);
    expect((err as PrivacyInvalidPatternError).index).toBe(1);
  });

  it('tries rules on a text', async () => {
    server.use(
      http.post('*/api/v1/privacy/test', () => HttpResponse.json({ text: 'CUIT **-********-*', found: ['ar_tax_id'] })),
    );
    await expect(api.test('CUIT 20-12345678-6', ['ar_tax_id'], [])).resolves.toEqual({
      text: 'CUIT **-********-*',
      found: ['ar_tax_id'],
    });
  });

  it('reads the last review of the history and maps a running one (spec 0066 §4.6)', async () => {
    server.use(http.get('*/api/v1/privacy/history-review', () => HttpResponse.json({})));
    await expect(api.latestReview()).resolves.toBeNull();
    server.use(
      http.get('*/api/v1/privacy/history-review', () =>
        HttpResponse.json({
          review: {
            id: 'r1',
            status: 'done',
            stage: 'done',
            scanned: 40,
            changed: 3,
            changed_other: 2,
            created_at: '2026-12-28T10:00:00Z',
            updated_at: '2026-12-28T10:01:00Z',
            finished_at: '2026-12-28T10:01:00Z',
          },
        }),
      ),
      http.post('*/api/v1/privacy/history-review', () => problem(409, 'review_running')),
    );
    await expect(api.latestReview()).resolves.toMatchObject({ status: 'done', changed: 3, changedOther: 2 });
    await expect(api.startReview()).rejects.toBeInstanceOf(PrivacyReviewRunningError);
  });
});
