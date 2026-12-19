import { describe, expect, it } from 'vitest';

import { filterMentionables, mentionAt, mentionIds, splitMentions } from './mentions';

const ana = { userId: 'a', displayName: 'Ana Pérez' };
const bob = { userId: 'b', displayName: 'Bruno' };

describe('mentions', () => {
  it('finds the @word at the caret', () => {
    expect(mentionAt('hola @an', 8)).toEqual({ start: 5, query: 'an' });
    expect(mentionAt('@', 1)).toEqual({ start: 0, query: '' });
    expect(mentionAt('mail@x', 6)).toBeNull();
    expect(mentionAt('hola @ana pérez', 15)).toBeNull();
  });

  it('filters by the start of any word', () => {
    expect(filterMentionables([ana, bob], 'pé')).toEqual([ana]);
    expect(filterMentionables([ana, bob], '')).toEqual([ana, bob]);
  });

  it('keeps only names still in the text, once', () => {
    expect(mentionIds('mira @Ana Pérez y @Ana Pérez', [ana, bob, ana])).toEqual(['a']);
    expect(mentionIds('nadie', [ana])).toEqual([]);
  });

  it('cuts the text around the names', () => {
    expect(splitMentions('hola @Ana Pérez, mira', ['Ana Pérez'])).toEqual([
      { text: 'hola ', mention: false },
      { text: '@Ana Pérez', mention: true },
      { text: ', mira', mention: false },
    ]);
    expect(splitMentions('sin', [])).toEqual([{ text: 'sin', mention: false }]);
  });
});
