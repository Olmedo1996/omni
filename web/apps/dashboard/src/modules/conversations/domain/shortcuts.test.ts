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
