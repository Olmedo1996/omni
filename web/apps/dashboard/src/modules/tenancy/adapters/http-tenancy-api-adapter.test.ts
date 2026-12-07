import { describe, expect, it } from 'vitest';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  ActiveTenantChangedError,
  EmailMismatchError,
  InvalidInvitationError,
  LastAdminError,
  NoActiveTenantError,
  type RateLimitedError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import { toError } from './http-tenancy-api-adapter';

const res = (status: number, data: unknown, headers: Record<string, string> = {}) => ({
  status,
  data,
  headers: new Headers(headers),
});

describe('toError', () => {
  it.each([
    ['no_active_tenant', 403, NoActiveTenantError],
    ['active_tenant_changed', 409, ActiveTenantChangedError],
    ['last_admin', 409, LastAdminError],
    ['version_conflict', 409, VersionConflictError],
    ['invalid_token', 400, InvalidInvitationError],
    ['invitation_email_mismatch', 403, EmailMismatchError],
  ])('translates %s', (code, status, cls) => {
    expect(toError(res(status, { code }))).toBeInstanceOf(cls);
  });

  it('keeps the fields of a validation error and the wait of a rate limit', () => {
    const v = toError(res(422, { code: 'validation_failed', errors: [{ field: 'name', code: 'required' }] }));
    expect(v).toBeInstanceOf(ValidationError);
    expect((v as ValidationError).fields).toEqual([{ field: 'name', code: 'required' }]);
    const r = toError(res(429, { code: 'rate_limited' }, { 'Retry-After': '120' }));
    expect((r as RateLimitedError).retryAfterSeconds).toBe(120);
  });

  it('401 is the shared UnauthenticatedError; anything else an ApiError', () => {
    expect(toError(res(401, { code: 'unauthorized' }))).toBeInstanceOf(UnauthenticatedError);
    expect(toError(res(503, {}))).toBeInstanceOf(ApiError);
  });
});
