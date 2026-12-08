import { renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { formatDateTime, formatNumber } from './format';
import i18n, { setLocale } from './index';
import { useDocumentTitle } from './use-document-title';

describe('language', () => {
  it('starts in Spanish in tests, whatever jsdom announces', () => {
    expect(i18n.language).toBe('es');
    expect(document.documentElement.lang).toBe('es');
    expect(i18n.t('common.language')).toBe('Idioma');
  });

  // Spec 0006 §5.5.
  it('moves <html lang> and the device preference together', async () => {
    await setLocale('en');
    expect(document.documentElement.lang).toBe('en');
    expect(localStorage.getItem('omni.locale')).toBe('en');
    expect(i18n.t('common.language')).toBe('Language');
  });

  it('picks the plural of a count', () => {
    const key = 'common.errors.rateLimitedSeconds';
    expect(i18n.t(key, { count: 1 })).toBe('Demasiados intentos. Vuelve a intentarlo en 1 segundo.');
    expect(i18n.t(key, { count: 30 })).toBe('Demasiados intentos. Vuelve a intentarlo en 30 segundos.');
  });

  it('titles the tab and follows the language', async () => {
    const { rerender } = renderHook(() => useDocumentTitle('common.language'));
    expect(document.title).toBe('Idioma · omni');
    await setLocale('en');
    rerender();
    expect(document.title).toBe('Language · omni');
  });
});

describe('formatting', () => {
  const date = '2026-12-08T15:30:00Z';

  it("uses the active language and the person's time zone", () => {
    expect(formatDateTime(date, 'es', 'Europe/Madrid')).toContain('16:30');
    expect(formatDateTime(date, 'en', 'UTC')).toContain('Dec 8, 2026');
    expect(formatNumber(1234.5, 'es')).toBe('1234,5');
    expect(formatNumber(1234.5, 'en')).toBe('1,234.5');
  });

  it('falls back to UTC with an unknown time zone', () => {
    expect(formatDateTime(date, 'es', 'Mars/Olympus')).toBe(formatDateTime(date, 'es', 'UTC'));
  });
});
