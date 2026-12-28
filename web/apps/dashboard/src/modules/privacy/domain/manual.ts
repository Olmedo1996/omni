// Hiding data by hand (spec 0066 §4.5): parts of a text in characters (code points), as the API takes them.

export interface TextRange {
  start: number;
  end: number;
}

/** What a text hidden whole becomes, as the server writes it. */
export const REDACTED_TEXT = '********';

/** A selection of a text field (UTF-16 offsets) as a range of characters; null when nothing is selected. */
export function selectionRange(text: string, from: number, to: number): TextRange | null {
  const a = Math.max(0, Math.min(from, to));
  const b = Math.min(text.length, Math.max(from, to));
  if (b <= a) return null;
  const start = Array.from(text.slice(0, a)).length;
  return { start, end: start + Array.from(text.slice(a, b)).length };
}

/** The text as the server would leave it: each character of a part becomes '*', but spaces. */
export function previewRedaction(text: string, ranges: readonly TextRange[], all: boolean): string {
  if (all) return text === '' ? text : REDACTED_TEXT;
  const chars = Array.from(text);
  for (const r of ranges) {
    for (let i = r.start; i < Math.min(r.end, chars.length); i++) {
      if (!/\s/u.test(chars[i] ?? '')) chars[i] = '*';
    }
  }
  return chars.join('');
}
