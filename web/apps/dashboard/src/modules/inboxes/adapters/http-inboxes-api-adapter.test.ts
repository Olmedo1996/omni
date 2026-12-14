import { describe, expect, it } from 'vitest';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  AlreadyConnectedError,
  CapabilityUnsupportedError,
  CredentialsMissingPermissionError,
  CredentialsRejectedError,
  ExternalIdInUseError,
  InboxLimitReachedError,
  InboxNameTakenError,
  NotConnectedError,
  NotFoundError,
  PhoneNotInAccountError,
  ProviderUnavailableError,
  type RateLimitedError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import { toError } from './http-inboxes-api-adapter';

const res = (status: number, data: unknown, headers: Record<string, string> = {}) => ({
  status,
  data,
  headers: new Headers(headers),
});

describe('toError', () => {
  it.each([
    ['not_found', 404, NotFoundError],
    ['version_conflict', 409, VersionConflictError],
    ['inbox_name_taken', 409, InboxNameTakenError],
    ['external_id_in_use', 409, ExternalIdInUseError],
    ['credentials_rejected', 422, CredentialsRejectedError],
    ['inbox_limit_reached', 422, InboxLimitReachedError],
    ['provider_unavailable', 503, ProviderUnavailableError],
    ['phone_not_in_business_account', 422, PhoneNotInAccountError],
    ['credentials_missing_permission', 422, CredentialsMissingPermissionError],
    ['not_connected', 409, NotConnectedError],
    ['capability_unsupported', 409, CapabilityUnsupportedError],
  ])('translates %s', (code, status, cls) => {
    expect(toError(res(status, { code }))).toBeInstanceOf(cls);
  });

  it('keeps the inbox that already has the account, the fields and the wait of a rate limit', () => {
    const a = toError(res(409, { code: 'already_connected', meta: { inbox_id: 'abc' } }));
    expect(a).toBeInstanceOf(AlreadyConnectedError);
    expect((a as AlreadyConnectedError).inboxId).toBe('abc');
    expect((toError(res(409, { code: 'already_connected' })) as AlreadyConnectedError).inboxId).toBeNull();

    const v = toError(res(422, { code: 'validation_failed', errors: [{ field: 'name', code: 'required' }] }));
    expect(v).toBeInstanceOf(ValidationError);
    expect((v as ValidationError).fields).toEqual([{ field: 'name', code: 'required' }]);
    const r = toError(res(429, { code: 'rate_limited' }, { 'Retry-After': '120' }));
    expect((r as RateLimitedError).retryAfterSeconds).toBe(120);
  });

  it('401 is the shared UnauthenticatedError; anything else an ApiError', () => {
    expect(toError(res(401, { code: 'unauthorized' }))).toBeInstanceOf(UnauthenticatedError);
    expect(toError(res(500, {}))).toBeInstanceOf(ApiError);
  });
});
