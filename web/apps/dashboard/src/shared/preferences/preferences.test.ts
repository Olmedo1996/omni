import { afterEach, describe, expect, it, vi } from 'vitest';

import { rememberLocale, resolveLocale, storedLocale } from './locale';
import { isNextOnResolve } from './next-on-resolve';
import { onPreferenceChange, readPreference, writePreference } from './storage';

// Spec 0006 §4 and §5: device preference, then the browser, then Spanish.
describe('resolveLocale', () => {
  it('prefers the device, then the first supported language of the browser, then es', () => {
    expect(resolveLocale('en', ['es-ES'])).toBe('en');
    expect(resolveLocale(null, ['fr-FR', 'en-GB', 'es'])).toBe('en');
    expect(resolveLocale(null, ['ES-ar'])).toBe('es');
    expect(resolveLocale(null, ['fr-FR'])).toBe('es');
    expect(resolveLocale(null, [])).toBe('es');
  });

  it('ignores an unknown stored value', () => {
    expect(resolveLocale('de', ['en'])).toBe('en');
  });
});

describe('device preferences', () => {
  afterEach(() => vi.restoreAllMocks());

  const blocked = () => {
    throw new DOMException('blocked', 'SecurityError');
  };

  it('remembers the language of the device', () => {
    expect(storedLocale()).toBeNull();
    rememberLocale('en');
    expect(storedLocale()).toBe('en');
    expect(localStorage.getItem('omni.locale')).toBe('en');
  });

  it('opens the next conversation after resolving unless the device turned it off (spec 0026)', () => {
    localStorage.removeItem('omni.nextOnResolve');
    expect(isNextOnResolve()).toBe(true);
    writePreference('omni.nextOnResolve', 'off');
    expect(isNextOnResolve()).toBe(false);
    writePreference('omni.nextOnResolve', 'on');
    expect(isNextOnResolve()).toBe(true);
  });

  it('ignores a stored value it does not know', () => {
    localStorage.setItem('omni.theme', 'pink');
    expect(readPreference('omni.theme', ['light', 'dark'])).toBeNull();
  });

  it('keeps preferences in memory while the tab lives when the device blocks storage', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(blocked);
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(blocked);
    expect(storedLocale()).toBeNull();
    rememberLocale('en');
    expect(storedLocale()).toBe('en');
  });

  it('keeps the new value when only writing fails (full storage)', () => {
    rememberLocale('es');
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(blocked);
    rememberLocale('en');
    expect(storedLocale()).toBe('en');
  });

  it('reports the changes of another tab for its key only', () => {
    const listener = vi.fn();
    const stop = onPreferenceChange('omni.locale', listener);
    window.dispatchEvent(new StorageEvent('storage', { key: 'omni.theme' }));
    expect(listener).not.toHaveBeenCalled();
    writePreference('omni.locale', 'en');
    window.dispatchEvent(new StorageEvent('storage', { key: 'omni.locale' }));
    expect(listener).toHaveBeenCalledTimes(1);
    stop();
    window.dispatchEvent(new StorageEvent('storage', { key: 'omni.locale' }));
    expect(listener).toHaveBeenCalledTimes(1);
  });
});
