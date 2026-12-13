import { describe, expect, it } from 'vitest';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  ForbiddenError,
  InvalidMemberError,
  NotFoundError,
  type RateLimitedError,
  TeamLimitReachedError,
  TeamNameTakenError,
  ValidationError,
} from '../domain/errors';
import { toError } from './http-teams-api-adapter';

const res = (status: number, data: unknown, headers: Record<string, string> = {}) => ({
  status,
  data,
  headers: new Headers(headers),
});

describe('toError', () => {
  it.each([
    ['forbidden', 403, ForbiddenError],
    ['not_found', 404, NotFoundError],
    ['team_name_taken', 409, TeamNameTakenError],
    ['team_limit_reached', 422, TeamLimitReachedError],
    ['invalid_member', 422, InvalidMemberError],
  ])('translates %s', (code, status, cls) => {
    expect(toError(res(status, { code }))).toBeInstanceOf(cls);
  });

  it('keeps the fields of a validation error and the wait of a rate limit', () => {
    const v = toError(res(422, { code: 'validation_failed', errors: [{ field: 'name', code: 'too_long' }] }));
    expect(v).toBeInstanceOf(ValidationError);
    expect((v as ValidationError).fields).toEqual([{ field: 'name', code: 'too_long' }]);
    const r = toError(res(429, { code: 'rate_limited' }, { 'Retry-After': '30' }));
    expect((r as RateLimitedError).retryAfterSeconds).toBe(30);
  });

  it('401 is the shared UnauthenticatedError; anything else an ApiError', () => {
    expect(toError(res(401, { code: 'unauthorized' }))).toBeInstanceOf(UnauthenticatedError);
    expect(toError(res(500, {}))).toBeInstanceOf(ApiError);
  });
});
