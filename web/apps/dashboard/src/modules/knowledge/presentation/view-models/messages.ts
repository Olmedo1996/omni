// Turns the errors of the knowledge adapter into message keys (spec 0041).

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';
import type { PlainMessageKey } from '@/shared/i18n';
import { type Message, msg } from '@/shared/i18n/message';

import {
  ForbiddenError,
  LimitError,
  NotFoundError,
  SlugTakenError,
  UrlTakenError,
  ValidationError,
  VersionConflictError,
} from '../../domain/errors';
import type { FieldProblem } from '../../domain/knowledge';

const MESSAGES: [new (...args: never[]) => Error, PlainMessageKey][] = [
  [UrlTakenError, msg('knowledge.errors.urlTaken')],
  [SlugTakenError, msg('knowledge.errors.slugTaken')],
  [LimitError, msg('knowledge.errors.limit')],
  [VersionConflictError, msg('knowledge.errors.versionConflict')],
  [ForbiddenError, msg('knowledge.errors.forbidden')],
  [NotFoundError, msg('knowledge.errors.notFound')],
  [UnauthenticatedError, msg('common.errors.sessionEnded')],
  [ValidationError, msg('common.errors.checkFields')],
  [ApiError, msg('common.errors.generic')],
];

/** Message for an error not tied to a field. */
export function errorMessage(err: unknown): Message {
  return { key: MESSAGES.find(([type]) => err instanceof type)?.[1] ?? msg('common.errors.offline') };
}

const PDF: Record<string, PlainMessageKey> = {
  required: msg('knowledge.pdf.required'),
  not_pdf: msg('knowledge.pdf.problems.not_pdf'),
  unreadable: msg('knowledge.pdf.problems.unreadable'),
  encrypted: msg('knowledge.pdf.problems.encrypted'),
  no_text: msg('knowledge.pdf.problems.no_text'),
  too_large: msg('knowledge.pdf.problems.too_large'),
  too_many_pages: msg('knowledge.pdf.problems.too_many_pages'),
  too_long: msg('knowledge.pdf.problems.too_long'),
};

/** The message of a field's problem. */
export function fieldMessage(field: string, problem: FieldProblem | string): PlainMessageKey {
  if (field === 'file' && problem === 'not_image') return msg('knowledge.help.logoNotImage');
  if (field === 'file' && problem === 'save_first') return msg('knowledge.help.logoSaveFirst');
  if (field === 'file') return PDF[problem] ?? msg('knowledge.pdf.problems.unreadable');
  if (field === 'slug' && problem === 'reserved') return msg('knowledge.help.slugReserved');
  if (field === 'slug' && problem === 'invalid') return msg('knowledge.help.slugInvalid');
  if (field === 'public' && problem === 'not_published') return msg('knowledge.help.notPublished');
  if (field === 'chat_inbox_id') return msg('knowledge.help.chatInvalid');
  if (field === 'color') return msg('knowledge.help.colorInvalid');
  if (field === 'website_url') return msg('knowledge.fields.urlInvalid');
  if (field === 'url')
    return problem === 'required' ? msg('common.fieldErrors.required') : msg('knowledge.fields.urlInvalid');
  if (problem === 'required') return msg('common.fieldErrors.required');
  if (problem === 'too_long') return msg('common.fieldErrors.too_long');
  return msg('knowledge.fields.invalid');
}

/** Field → message of the backend's ValidationError (empty for other errors). */
export function serverFieldErrors(err: unknown): Record<string, PlainMessageKey> {
  if (!(err instanceof ValidationError)) return {};
  return Object.fromEntries(err.fields.map((f) => [f.field, fieldMessage(f.field, f.code)]));
}
