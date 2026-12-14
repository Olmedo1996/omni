// Parity of the translations (spec 0006 §11) and the compile-time checks of ADR-0038: the
// `@ts-expect-error` lines below fail `pnpm typecheck` if TypeScript stops catching them.
import { describe, expect, it } from 'vitest';

import i18n from './index';
import { lazyTexts, loadLazyTexts } from './lazy-texts';
import { en } from './locales/en';
import { es } from './locales/es';
import type { Translation } from './translation';

/** `{ a: { b: 'x' } }` → `{ 'a.b': 'x' }`. */
function flatten(tree: object, prefix = ''): Record<string, string> {
  return Object.fromEntries(
    Object.entries(tree).flatMap(([key, value]) =>
      typeof value === 'string' ? [[prefix + key, value]] : Object.entries(flatten(value, `${prefix}${key}.`)),
    ),
  );
}

const placeholders = (text: string) => [...text.matchAll(/\{\{\s*([\w.]+)/g)].map((m) => m[1]).sort();

function differences(a: Record<string, string>, b: Record<string, string>): string[] {
  const keys = new Set([...Object.keys(a), ...Object.keys(b)]);
  return [...keys].sort().flatMap((key) => {
    const [x, y] = [a[key], b[key]];
    if (x === undefined || y === undefined) return [`${key}: missing in one language`];
    if (!x.trim() || !y.trim()) return [`${key}: empty`];
    return placeholders(x).join() === placeholders(y).join() ? [] : [`${key}: different placeholders`];
  });
}

describe('translations', () => {
  it('has the same keys and placeholders in es and en, none empty', () => {
    expect(differences(flatten(es), flatten(en))).toEqual([]);
  });

  it('has the same keys and placeholders in the lazy texts, and they load in both languages', () => {
    expect(differences(flatten(lazyTexts.es), flatten(lazyTexts.en))).toEqual([]);
    loadLazyTexts();
    expect(i18n.t('ssoSettings.settings.title', { lng: 'es' })).toBe('Inicio de sesión');
    expect(i18n.t('ssoSettings.settings.title', { lng: 'en' })).toBe(lazyTexts.en.ssoSettings.settings.title);
  });

  it('detects a missing key, an empty text and a lost placeholder', () => {
    expect(differences({ a: 'x', b: 'y', c: '{{n}}' }, { b: ' ', c: 'z' })).toEqual([
      'a: missing in one language',
      'b: empty',
      'c: different placeholders',
    ]);
  });

  it('does not compile a mistyped key or an incomplete translation', () => {
    // @ts-expect-error -- unknown key
    expect(i18n.t('common.langage')).toBe('common.langage');
    // @ts-expect-error -- `b` is missing
    const incomplete: Translation<{ a: string; b: string }> = { a: 'x' };
    expect(incomplete).toBeDefined();
  });
});
