import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { afterEach, describe, expect, it } from 'vitest';

import { setSystemDark } from '@/test/browser-apis';

import { setTheme, storedTheme, watchTheme } from './theme';

const isDark = () => document.documentElement.classList.contains('dark');

// The classic script of index.html: it paints the theme before the app loads (spec 0006 §5.7).
const themeInit = new Function(readFileSync(join(process.cwd(), 'public/theme-init.js'), 'utf8'));

describe('theme-init.js', () => {
  it.each([
    [null, false, false],
    [null, true, true],
    ['system', true, true],
    ['light', true, false],
    ['dark', false, true],
    ['pink', true, true],
  ])('stored %s with a dark system %s paints dark: %s', (stored, system, dark) => {
    if (stored) localStorage.setItem('omni.theme', stored);
    setSystemDark(system);
    themeInit();
    expect(isDark()).toBe(dark);
    expect(document.documentElement.style.colorScheme).toBe(dark ? 'dark' : 'light');
  });
});

describe('theme', () => {
  let stop = () => {};
  afterEach(() => stop());

  it('is "system" until the person chooses, and remembers the choice', () => {
    expect(storedTheme()).toBe('system');
    setTheme('dark');
    expect(isDark()).toBe(true);
    expect(localStorage.getItem('omni.theme')).toBe('dark');
  });

  it('follows the system only with the "system" option', () => {
    stop = watchTheme();
    setSystemDark(true);
    expect(isDark()).toBe(true);
    setTheme('light');
    setSystemDark(false);
    setSystemDark(true);
    expect(isDark()).toBe(false);
  });

  it('applies the choice of another tab', () => {
    stop = watchTheme();
    localStorage.setItem('omni.theme', 'dark');
    window.dispatchEvent(new StorageEvent('storage', { key: 'omni.theme' }));
    expect(isDark()).toBe(true);
  });
});
