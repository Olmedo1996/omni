// Messages of the errors every module shares.
import type { PlainMessageKey } from '.';
import { type Message, msg } from './message';

/** "2 minutes", "30 seconds": rounded up, so the user never retries too early. */
export function rateLimitedMessage(seconds: number): Message {
  return seconds < 60
    ? { key: 'common.errors.rateLimitedSeconds', values: { count: seconds } }
    : { key: 'common.errors.rateLimitedMinutes', values: { count: Math.ceil(seconds / 60) } };
}

const FIELD_MESSAGES: Record<string, PlainMessageKey> = {
  required: msg('common.fieldErrors.required'),
  too_long: msg('common.fieldErrors.too_long'),
  invalid_email: msg('common.fieldErrors.invalid_email'),
  invalid_locale: msg('common.fieldErrors.invalid_locale'),
  invalid_time_zone: msg('common.fieldErrors.invalid_time_zone'),
  invalid_role: msg('common.fieldErrors.invalid_role'),
  invalid_phone: msg('common.fieldErrors.invalid_phone'),
  too_short: msg('common.fieldErrors.too_short'),
  invalid_characters: msg('common.fieldErrors.invalid_characters'),
  // These two quote a limit, which i18next fills from its default variables.
  password_too_short: 'common.fieldErrors.password_too_short' as PlainMessageKey,
  password_too_long: 'common.fieldErrors.password_too_long' as PlainMessageKey,
  password_too_common: msg('common.fieldErrors.password_too_common'),
  password_equals_email: msg('common.fieldErrors.password_equals_email'),
  invalid_password: msg('common.fieldErrors.invalid_password'),
};

/** Key for a field error code of the backend. */
export function fieldErrorMessage(code: string): PlainMessageKey {
  return FIELD_MESSAGES[code] ?? msg('common.fieldErrors.invalid');
}
