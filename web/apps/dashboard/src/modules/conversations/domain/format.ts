// The formatting buttons of the composer (spec 0039): each one is a change to the text, written
// in the limited Markdown that the server converts for each channel. Pure functions: the
// composer applies the result to the box in a way that keeps undo working.

/** A change to make: replace [start, end) with `text`, then select [selStart, selEnd). */
export interface Edit {
  start: number;
  end: number;
  text: string;
  selStart: number;
  selEnd: number;
}

export type Mark = 'bold' | 'italic' | 'strike' | 'code';

const MARKS: Record<Mark, string> = { bold: '**', italic: '_', strike: '~~', code: '`' };

/** The channels whose replies can carry formatting (spec 0039 §7); the web chat shows plain text. */
export const FORMATTING_PROVIDERS: readonly string[] = ['whatsapp', 'telegram', 'email'];

/**
 * Bold, italic, strikethrough or code around the selection: the marks go on each side, or come
 * off when the selection already has them. With nothing selected the caret lands between them.
 */
export function toggleMark(value: string, start: number, end: number, mark: Mark): Edit {
  const m = MARKS[mark];
  const selected = value.slice(start, end);
  if (selected.length >= 2 * m.length && selected.startsWith(m) && selected.endsWith(m)) {
    const inner = selected.slice(m.length, selected.length - m.length);
    return { start, end, text: inner, selStart: start, selEnd: start + inner.length };
  }
  if (value.slice(start - m.length, start) === m && value.slice(end, end + m.length) === m) {
    return {
      start: start - m.length,
      end: end + m.length,
      text: selected,
      selStart: start - m.length,
      selEnd: end - m.length,
    };
  }
  // Spaces stay outside the marks: "**hola **" is not bold in Markdown.
  const lead = selected.length - selected.trimStart().length;
  const trail = selected.length - selected.trimEnd().length;
  const core = selected.trim();
  const text = `${selected.slice(0, lead)}${m}${core}${m}${selected.slice(selected.length - trail)}`;
  const at = start + lead + m.length;
  return { start, end, text, selStart: at, selEnd: at + core.length };
}

/** A bulleted or numbered list from the lines the selection touches (a line already in one stays). */
export function toggleList(value: string, start: number, end: number, ordered: boolean): Edit {
  const from = value.lastIndexOf('\n', start - 1) + 1;
  const next = value.indexOf('\n', end);
  const to = next === -1 ? value.length : next;
  const lines = value.slice(from, to).split('\n');
  const marked = ordered ? /^\d+\.\s/ : /^[-*]\s/;
  const all = lines.every((l) => marked.test(l));
  const text = lines
    .map((l, i) => (all ? l.replace(marked, '') : marked.test(l) ? l : `${ordered ? `${i + 1}.` : '-'} ${l}`))
    .join('\n');
  return { start: from, end: to, text, selStart: from + text.length, selEnd: from + text.length };
}

/** A link on the selection, or the address itself as the text when nothing is selected. */
export function insertLink(value: string, start: number, end: number, url: string): Edit {
  const label = value.slice(start, end).trim() || url;
  const text = `[${label}](${url})`;
  return { start, end, text, selStart: start + text.length, selEnd: start + text.length };
}

/** The shortcut of a key pressed with Ctrl or Cmd (spec 0039 §9), or null. */
export function shortcutMark(key: string, shift: boolean): Mark | 'link' | null {
  const k = key.toLowerCase();
  if (!shift && k === 'b') return 'bold';
  if (!shift && k === 'i') return 'italic';
  if (!shift && k === 'k') return 'link';
  if (shift && k === 'x') return 'strike';
  return null;
}
