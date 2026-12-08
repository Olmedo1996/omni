import { z } from 'zod';

import type { PlainMessageKey } from '@/shared/i18n';
import { msg } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';

import { PASSWORD_MAX_LENGTH, PASSWORD_MIN_LENGTH, passwordLength } from '../../../domain/password-policy';

// Client rules are a help; the backend decides (spec 0003 §9). Messages are keys: the forms
// translate them. The ones that quote a limit take it from i18next's default variables.

export const emailField = z
  .string()
  .trim()
  .min(1, msg('identity.validation.emailRequired'))
  .pipe(z.email(msg('common.fieldErrors.invalid_email')));

export const newPasswordField = z
  .string()
  .refine((p) => passwordLength(p) >= PASSWORD_MIN_LENGTH, 'common.fieldErrors.password_too_short' as PlainMessageKey)
  .refine((p) => passwordLength(p) <= PASSWORD_MAX_LENGTH, 'common.fieldErrors.password_too_long' as PlainMessageKey);

export const displayNameField = z
  .string()
  .trim()
  .min(1, msg('identity.validation.nameRequired'))
  .max(LIMITS.nameMax, 'identity.validation.nameTooLong' as PlainMessageKey);
