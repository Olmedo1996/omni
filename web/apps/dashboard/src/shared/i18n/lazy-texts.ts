// Texts that load with their lazy page instead of with the app (ADR-0023 budget). Only
// pages few people open, such as admin settings, belong here: the rest ships with the app.
// The replies texts (spec 0024) and the bulk actions texts (spec 0026) are here too: they load
// with the inbox, itself a lazy page. So do the automatic assignment texts (spec 0027), apart from
// the availability, which the user menu shows everywhere.
// The page imports `loadLazyTexts` from this file's module and calls it at module level, so
// the texts are there before its first render, in both languages.
import i18n from './index';

import { assignment as enAssignment } from './locales/en/assignment';
import { bulk as enBulk } from './locales/en/bulk';
import { inboxHealth as enInboxHealth } from './locales/en/inbox-health';
import { replies as enReplies } from './locales/en/replies';
import { ssoSettings as enSsoSettings } from './locales/en/sso-settings';
import { assignment as esAssignment } from './locales/es/assignment';
import { bulk as esBulk } from './locales/es/bulk';
import { inboxHealth as esInboxHealth } from './locales/es/inbox-health';
import { replies as esReplies } from './locales/es/replies';
import { ssoSettings as esSsoSettings } from './locales/es/sso-settings';

export const lazyTexts = {
  es: {
    ssoSettings: esSsoSettings,
    inboxHealth: esInboxHealth,
    replies: esReplies,
    bulk: esBulk,
    assignment: esAssignment,
  },
  en: {
    ssoSettings: enSsoSettings,
    inboxHealth: enInboxHealth,
    replies: enReplies,
    bulk: enBulk,
    assignment: enAssignment,
  },
};

/** Adds the lazy texts to i18next. Safe to call more than once. */
export function loadLazyTexts(): void {
  for (const [lng, texts] of Object.entries(lazyTexts)) i18n.addResourceBundle(lng, 'translation', texts, true, true);
}
