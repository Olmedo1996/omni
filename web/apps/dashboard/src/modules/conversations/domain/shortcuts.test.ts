import { describe, expect, it } from 'vitest';

import { type KeyInput, neighbor, shortcutFor } from './shortcuts';

const key = (k: string, over: Partial<KeyInput> = {}): KeyInput => ({
  key: k,
  ctrlKey: false,
  metaKey: false,
  altKey: false,
  typing: false,
  ...over,
});

describe('shortcutFor', () => {
  it('maps single keys only when not typing', () => {
    expect(shortcutFor(key('j'))).toBe('next');
    expect(shortcutFor(key('k'))).toBe('previous');
    expect(shortcutFor(key('?'))).toBe('help');
    expect(shortcutFor(key('j', { typing: true }))).toBeNull();
  });

  it('marks with x and clears with Esc, never while typing', () => {
    expect(shortcutFor(key('x'))).toBe('select');
    expect(shortcutFor(key('Escape'))).toBe('clear');
    expect(shortcutFor(key('x', { typing: true }))).toBeNull();
    expect(shortcutFor(key('Escape', { typing: true }))).toBeNull();
  });

  it('opens the palette with Ctrl/Cmd+K, even while typing', () => {
    expect(shortcutFor(key('k', { ctrlKey: true, typing: true }))).toBe('palette');
    expect(shortcutFor(key('K', { metaKey: true }))).toBe('palette');
  });

  it('ignores other combinations', () => {
    expect(shortcutFor(key('j', { ctrlKey: true }))).toBeNull();
    expect(shortcutFor(key('j', { altKey: true }))).toBeNull();
    expect(shortcutFor(key('r', { altKey: true, ctrlKey: true, code: 'KeyR' }))).toBeNull();
    expect(shortcutFor(key('r', { altKey: true, shiftKey: true, code: 'KeyR' }))).toBeNull();
    expect(shortcutFor(key('q', { altKey: true, code: 'KeyQ' }))).toBeNull();
  });

  it('reads Alt keys by the physical key, also while typing (spec 0057)', () => {
    // On macOS Option + R gives "®": the code still says R.
    expect(shortcutFor(key('®', { altKey: true, code: 'KeyR', typing: true }))).toBe('reply');
    expect(shortcutFor(key('n', { altKey: true, code: 'KeyN' }))).toBe('note');
    expect(shortcutFor(key('e', { altKey: true, code: 'KeyE' }))).toBe('resolve');
    expect(shortcutFor(key('o', { altKey: true, code: 'KeyO' }))).toBe('reopen');
    expect(shortcutFor(key('a', { altKey: true, code: 'KeyA' }))).toBe('assignMe');
    expect(shortcutFor(key('x', { altKey: true, code: 'KeyX' }))).toBe('markOpen');
    expect(shortcutFor(key('j', { altKey: true, code: 'KeyJ', typing: true }))).toBe('next');
    expect(shortcutFor(key('k', { altKey: true, code: 'KeyK' }))).toBe('previous');
  });

  it('shows the help with Ctrl/Cmd + /, even while typing', () => {
    expect(shortcutFor(key('/', { ctrlKey: true, typing: true }))).toBe('help');
    expect(shortcutFor(key('/', { metaKey: true, shiftKey: true }))).toBe('help');
  });
});

describe('neighbor', () => {
  const ids = ['a', 'b', 'c'];
  it('moves and stops at the ends', () => {
    expect(neighbor(ids, 'a', 1)).toBe('b');
    expect(neighbor(ids, 'c', 1)).toBe('c');
    expect(neighbor(ids, 'a', -1)).toBe('a');
  });
  it('starts at the first (or last) when nothing is open', () => {
    expect(neighbor(ids, null, 1)).toBe('a');
    expect(neighbor(ids, null, -1)).toBe('c');
    expect(neighbor([], null, 1)).toBeNull();
  });
});
