import { describe, expect, it } from 'vitest';

import { previewRedaction, REDACTED_TEXT, selectionRange } from './manual';

describe('hiding by hand (spec 0066 §4.5)', () => {
  it('turns a selection into characters, not UTF-16 units', () => {
    const text = '😀 mi pin 1234';
    const at = text.indexOf('1234');
    expect(selectionRange(text, at, at + 4)).toEqual({ start: 9, end: 13 });
    expect(selectionRange(text, 5, 5)).toBeNull();
    expect(selectionRange(text, at + 4, at)).toEqual({ start: 9, end: 13 });
  });

  it('previews what the server writes', () => {
    expect(previewRedaction('mi clave es Hola 123', [{ start: 12, end: 20 }], false)).toBe('mi clave es **** ***');
    expect(previewRedaction('todo', [], true)).toBe(REDACTED_TEXT);
    expect(previewRedaction('', [], true)).toBe('');
  });
});
