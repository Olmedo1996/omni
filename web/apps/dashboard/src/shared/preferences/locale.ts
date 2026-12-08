import { readPreference, writePreference } from './storage';

export const LOCALES = ['es', 'en'] as const;
export type Locale = (typeof LOCALES)[number];

export function isLocale(value: unknown): value is Locale {
  return LOCALES.some((locale) => locale === value);
}

/** Device preference → first of the browser languages that we speak → Spanish (spec 0006 §4). */
export function resolveLocale(stored: string | null, navigatorLanguages: readonly string[]): Locale {
  const fromBrowser = navigatorLanguages.map((tag) => tag.toLowerCase().split('-')[0]).find(isLocale);
  return isLocale(stored) ? stored : (fromBrowser ?? 'es');
}

export const storedLocale = (): Locale | null => readPreference('omni.locale', LOCALES);
export const rememberLocale = (locale: Locale): void => writePreference('omni.locale', locale);
