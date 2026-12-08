import type { Translation } from '../../translation';
import type { common as es } from '../es/common';

export const common = {
  language: 'Language',
  languages: { es: 'Español', en: 'English' },
  languageNotSaved: 'The language could not be saved. Try again.',
  theme: 'Theme',
  themes: { light: 'Light', dark: 'Dark', system: 'System' },
  logout: 'Log out',
  retrySeconds_one: 'Try again in {{count}} second.',
  retrySeconds_other: 'Try again in {{count}} seconds.',
} satisfies Translation<typeof es>;
