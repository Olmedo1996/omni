import { describe, expect, it } from 'vitest';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  ContactDeletedError,
  ContactErasedError,
  ContactMergedError,
  DuplicateContactError,
  DuplicateDeletedContactError,
  ForbiddenError,
  InvalidCursorError,
  MergeNotUndoableError,
  MergeOpenConversationError,
  NotFoundError,
  type RateLimitedError,
  SameContactError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import { toError } from './http-contacts-api-adapter';

const res = (status: number, data: unknown, headers: Record<string, string> = {}) => ({
  status,
  data,
  headers: new Headers(headers),
});

describe('toError', () => {
  it.each([
    ['forbidden', 403, ForbiddenError],
    ['not_found', 404, NotFoundError],
    ['version_conflict', 409, VersionConflictError],
    ['duplicate_deleted_contact', 409, DuplicateDeletedContactError],
    ['contact_deleted', 409, ContactDeletedError],
    ['contact_erased', 409, ContactErasedError],
    ['invalid_cursor', 422, InvalidCursorError],
    ['contact_merged', 409, ContactMergedError],
    ['same_contact', 422, SameContactError],
    ['merge_open_conversation', 409, MergeOpenConversationError],
    ['merge_not_undoable', 409, MergeNotUndoableError],
  ])('translates %s', (code, status, cls) => {
    expect(toError(res(status, { code }))).toBeInstanceOf(cls);
  });

  it('keeps the other contact of a duplicate, the fields and the wait of a rate limit', () => {
    const d = toError(res(409, { code: 'duplicate_contact', meta: { contact_id: 'abc' } }));
    expect(d).toBeInstanceOf(DuplicateContactError);
    expect((d as DuplicateContactError).contactId).toBe('abc');
    expect((toError(res(409, { code: 'duplicate_contact' })) as DuplicateContactError).contactId).toBeNull();

    const v = toError(res(422, { code: 'validation_failed', errors: [{ field: 'phone', code: 'invalid_phone' }] }));
    expect(v).toBeInstanceOf(ValidationError);
    expect((v as ValidationError).fields).toEqual([{ field: 'phone', code: 'invalid_phone' }]);
    const r = toError(res(429, { code: 'rate_limited' }, { 'Retry-After': '30' }));
    expect((r as RateLimitedError).retryAfterSeconds).toBe(30);
  });

  it('401 is the shared UnauthenticatedError; anything else an ApiError', () => {
    expect(toError(res(401, { code: 'unauthorized' }))).toBeInstanceOf(UnauthenticatedError);
    expect(toError(res(500, {}))).toBeInstanceOf(ApiError);
  });
});
