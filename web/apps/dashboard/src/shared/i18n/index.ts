// The i18next instance. Both languages ship with the app: it starts synchronously, without a
// flash of the wrong language.
import i18n, { type ParseKeys, type ParseKeysWithoutVariables } from 'i18next';
import { initReactI18next } from 'react-i18next';

import { LIMITS } from '@/shared/limits';
import { type Locale, rememberLocale, resolveLocale, storedLocale } from '@/shared/preferences/locale';
import type { lazyTexts } from './lazy-texts';
import { en } from './locales/en';
import { es } from './locales/es';

declare module 'i18next' {
  interface CustomTypeOptions {
    // The texts of lazy pages are part of the type: a key is checked even before they load.
    resources: { translation: typeof es & typeof lazyTexts.es };
  }
}

/** A key that exists in the translations: what view-models and schemas return instead of texts. */
export type MessageKey = ParseKeys;
/** A key whose text takes no values, safe to pass on to `t()` from a wrapper. */
export type PlainMessageKey = ParseKeysWithoutVariables;

// `<html lang>` always matches what is shown (spec 0006 §5.5); registered before init, which
// already emits the event. The API client sends it as Accept-Language.
i18n.on('languageChanged', (language) => {
  document.documentElement.lang = language;
});

void i18n.use(initReactI18next).init({
  resources: { es: { translation: es }, en: { translation: en } },
  lng: resolveLocale(storedLocale(), navigator.languages),
  fallbackLng: 'es',
  initAsync: false,
  // React already escapes what it renders.
  interpolation: { escapeValue: false, defaultVariables: LIMITS },
});

/** Shows the interface in `locale` and remembers it on this device (spec 0006 §5.1). */
export async function setLocale(locale: Locale): Promise<void> {
  rememberLocale(locale);
  await i18n.changeLanguage(locale);
}

export default i18n;
