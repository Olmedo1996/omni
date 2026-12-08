import type { Translation } from '../../translation';
import type { common as es } from '../es/common';

export const common = {
  language: 'Language',
  languages: { es: 'Español', en: 'English' },
  languageNotSaved: 'The language could not be saved. Try again.',
  theme: 'Theme',
  themes: { light: 'Light', dark: 'Dark', system: 'System' },
  logout: 'Log out',
  loading: 'Loading…',
  retry: 'Try again',
  errors: {
    offline: 'You are offline. Check your connection and try again.',
    generic: 'Something went wrong. Try again in a few minutes.',
    sessionEnded: 'Your session ended. Log in again.',
    checkFields: 'Check the highlighted fields.',
    rateLimitedSeconds_one: 'Too many attempts. Try again in {{count}} second.',
    rateLimitedSeconds_other: 'Too many attempts. Try again in {{count}} seconds.',
    rateLimitedMinutes_one: 'Too many attempts. Try again in {{count}} minute.',
    rateLimitedMinutes_other: 'Too many attempts. Try again in {{count}} minutes.',
  },
  fieldErrors: {
    invalid: 'Invalid value.',
    required: 'This field is required.',
    too_long: 'It is too long.',
    invalid_email: 'Enter a valid email.',
    invalid_locale: 'Invalid language.',
    invalid_time_zone: 'Invalid time zone.',
    password_too_short: 'At least {{passwordMin}} characters.',
    password_too_long: 'At most {{passwordMax}} characters.',
    password_too_common: 'That password is too common. Choose another.',
    password_equals_email: 'The password cannot be your email.',
    invalid_role: 'Invalid role.',
    invalid_password: 'The password is not correct.',
  },
} satisfies Translation<typeof es>;
