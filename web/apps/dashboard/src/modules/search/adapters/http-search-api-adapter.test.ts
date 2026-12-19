import { describe, expect, it } from 'vitest';

import { ApiError } from '@/shared/http/api-error';

import { QueryTooShortError, RateLimitedError, SearchTimeoutError } from '../domain/errors';
import { toError, toMessage } from './http-search-api-adapter';

const res = (status: number, data: unknown, headers: Record<string, string> = {}) => ({
  status,
  data,
  headers: new Headers(headers),
});

describe('search adapter (spec 0032)', () => {
  it('reads a message with its snippet', () => {
    const m = toMessage(res(200, {}), {
      id: 'm1',
      conversation_id: 'c1',
      conversation_number: 7,
      kind: 'note',
      sender_type: 'user',
      conversation_status: 'resolved',
      snippet: { text: 'hola', cut_start: true, cut_end: false, ranges: [{ start: 0, end: 4 }, { bad: 1 }] },
    });
    expect(m).toMatchObject({ id: 'm1', kind: 'note', senderType: 'user', conversationStatus: 'resolved' });
    expect(m.snippet).toEqual({ text: 'hola', cutStart: true, cutEnd: false, ranges: [{ start: 0, end: 4 }] });
  });

  it('translates the problem codes', () => {
    expect(toError(res(503, { code: 'search_timeout' }))).toBeInstanceOf(SearchTimeoutError);
    expect(toError(res(422, { code: 'query_too_short' }))).toBeInstanceOf(QueryTooShortError);
    const rl = toError(res(429, { code: 'rate_limited' }, { 'Retry-After': '12' }));
    expect(rl).toBeInstanceOf(RateLimitedError);
    expect((rl as RateLimitedError).retryAfterSeconds).toBe(12);
    expect(toError(res(500, {}))).toBeInstanceOf(ApiError);
  });
});
