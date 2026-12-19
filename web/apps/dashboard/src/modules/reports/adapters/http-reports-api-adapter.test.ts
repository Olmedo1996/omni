import { describe, expect, it } from 'vitest';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import { RateLimitedError, ReportTimeoutError } from '../domain/errors';
import { toError } from './http-reports-api-adapter';

const res = (status: number, data: unknown, headers: Record<string, string> = {}) => ({
  status,
  data,
  headers: new Headers(headers),
});

describe('reports adapter (spec 0033)', () => {
  it('translates the problem codes', () => {
    expect(toError(res(503, { code: 'report_timeout' }))).toBeInstanceOf(ReportTimeoutError);
    const rl = toError(res(429, { code: 'rate_limited' }, { 'Retry-After': '7' }));
    expect(rl).toBeInstanceOf(RateLimitedError);
    expect((rl as RateLimitedError).retryAfterSeconds).toBe(7);
    expect((toError(res(429, {})) as RateLimitedError).retryAfterSeconds).toBe(60);
    expect(toError(res(401, {}))).toBeInstanceOf(UnauthenticatedError);
    expect(toError(res(403, {}))).toBeInstanceOf(ApiError);
  });
});
