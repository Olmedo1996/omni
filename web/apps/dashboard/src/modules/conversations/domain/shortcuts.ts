// Keyboard shortcuts of the inbox (spec 0015 §9). Pure: the page reads the event and acts.

// `x` marks the focused conversation and Esc clears the marks (spec 0026 §9). The Alt keys
// (spec 0057, as libredesk does) act on the open conversation and work while typing.
export type Shortcut =
  | 'next'
  | 'previous'
  | 'help'
  | 'palette'
  | 'select'
  | 'clear'
  | 'reply'
  | 'note'
  | 'resolve'
  | 'reopen'
  | 'assignMe'
  | 'markOpen';

export interface KeyInput {
  key: string;
  /** The physical key: on macOS, Option + a letter changes `key` to a symbol. */
  code?: string;
  ctrlKey: boolean;
  metaKey: boolean;
  altKey: boolean;
  shiftKey?: boolean;
  /** The key was pressed while typing in a field. */
  typing: boolean;
}

const ALT_KEYS: Record<string, Shortcut> = {
  KeyJ: 'next',
  KeyK: 'previous',
  KeyR: 'reply',
  KeyN: 'note',
  KeyE: 'resolve',
  KeyO: 'reopen',
  KeyA: 'assignMe',
  KeyX: 'markOpen',
};

/** The palette, the help and the Alt keys work even while typing; single keys never do. */
export function shortcutFor(e: KeyInput): Shortcut | null {
  if (e.altKey) {
    if (e.ctrlKey || e.metaKey || e.shiftKey) return null;
    return (e.code && ALT_KEYS[e.code]) || null;
  }
  if (e.ctrlKey || e.metaKey) {
    if (e.key.toLowerCase() === 'k') return 'palette';
    // Some layouts put `/` on a shifted key, so Shift is allowed here.
    if (e.key === '/') return 'help';
    return null;
  }
  if (e.typing) return null;
  switch (e.key) {
    case 'j':
      return 'next';
    case 'k':
      return 'previous';
    case '?':
      return 'help';
    case 'x':
      return 'select';
    case 'Escape':
      return 'clear';
    default:
      return null;
  }
}

/** The id next to `current` in the list; the first one when nothing is open. */
export function neighbor(ids: readonly string[], current: string | null, direction: 1 | -1): string | null {
  if (ids.length === 0) return null;
  const i = current === null ? -1 : ids.indexOf(current);
  if (i === -1) return ids[direction === 1 ? 0 : ids.length - 1] ?? null;
  return ids[i + direction] ?? current;
}
