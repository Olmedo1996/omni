// Texts that load with their lazy page instead of with the app (ADR-0023 budget). Only
// pages few people open, such as admin settings, belong here: the rest ships with the app.
// The page imports `loadLazyTexts` from this file's module and calls it at module level, so
// the texts are there before its first render, in both languages.
import i18n from './index';

import { inboxHealth as enInboxHealth } from './locales/en/inbox-health';
import { ssoSettings as enSsoSettings } from './locales/en/sso-settings';
import { inboxHealth as esInboxHealth } from './locales/es/inbox-health';
import { ssoSettings as esSsoSettings } from './locales/es/sso-settings';

export const lazyTexts = {
  es: { ssoSettings: esSsoSettings, inboxHealth: esInboxHealth },
  en: { ssoSettings: enSsoSettings, inboxHealth: enInboxHealth },
};

/** Adds the lazy texts to i18next. Safe to call more than once. */
export function loadLazyTexts(): void {
  for (const [lng, texts] of Object.entries(lazyTexts)) i18n.addResourceBundle(lng, 'translation', texts, true, true);
}
