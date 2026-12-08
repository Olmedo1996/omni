// View-models and schemas return keys, never texts: whoever renders translates, so what is on
// screen changes language at once (spec 0006 plan §3).
import { useTranslation } from 'react-i18next';

import type { MessageKey, PlainMessageKey } from '.';

export interface Message {
  key: MessageKey;
  values?: Record<string, number | string>;
}

/** Types a literal as a key, so a text written by mistake does not compile. */
export const msg = (key: PlainMessageKey): PlainMessageKey => key;

/**
 * Translates a Message, or the key that a form library stores as a plain string. The only place
 * that loosens the typed `t`: keys are checked where they are written, with `Message` or `msg`.
 */
export function useTranslateMessage() {
  const { t } = useTranslation();
  const translate = t as unknown as (key: string, values?: object) => string;
  return (message: Message | string | undefined): string | undefined => {
    if (message === undefined) return undefined;
    return typeof message === 'string' ? translate(message) : translate(message.key, message.values);
  };
}
