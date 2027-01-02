import { describe, expect, it } from 'vitest';

import { EMOJI_GROUPS, EMOJIS, recentEmojis, rememberEmoji, searchEmojis } from './emoji-data';

function memory() {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
}

describe('emojis of the composer (spec 0084)', () => {
  it('finds them in Spanish or English, with or without accents', () => {
    expect(searchEmojis('corazon rojo').map((e) => e.char)).toEqual(['❤️']);
    expect(searchEmojis('gracias').map((e) => e.char)).toContain('🙏');
    expect(searchEmojis('thumbs').map((e) => e.char)).toEqual(['👍', '👎']);
    expect(searchEmojis('  ')).toEqual([]);
  });

  it('keeps every group full and without repeats', () => {
    const all = EMOJI_GROUPS.flatMap((g) => EMOJIS[g].map((e) => e.char));
    expect(new Set(all).size).toBe(all.length);
    for (const g of EMOJI_GROUPS) expect(EMOJIS[g].every((e) => e.char && e.words)).toBe(true);
  });

  it('remembers the last ones used, newest first', () => {
    const s = memory();
    rememberEmoji('👍', s);
    rememberEmoji('🙏', s);
    rememberEmoji('👍', s);
    expect(recentEmojis(s)).toEqual(['👍', '🙏']);
  });
});
