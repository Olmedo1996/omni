import type { Translation } from '../../translation';
import type { common as es } from '../es/common';

export const common = {
  language: 'Language',
  retrySeconds_one: 'Try again in {{count}} second.',
  retrySeconds_other: 'Try again in {{count}} seconds.',
} satisfies Translation<typeof es>;
