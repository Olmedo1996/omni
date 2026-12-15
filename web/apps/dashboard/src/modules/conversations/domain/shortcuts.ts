// Keyboard shortcuts of the inbox (spec 0015 §9). Pure: the page reads the event and acts.

// `x` marks the focused conversation and Esc clears the marks (spec 0026 §9).
export type Shortcut = 'next' | 'previous' | 'help' | 'palette' | 'select' | 'clear';

export interface KeyInput {
  key: string;
  ctrlKey: boolean;
  metaKey: boolean;
  altKey: boolean;
  /** The key was pressed while typing in a field. */
  typing: boolean;
}

/** The palette opens even while typing; single keys never do, so typing is never hijacked. */
export function shortcutFor(e: KeyInput): Shortcut | null {
  if (e.altKey) return null;
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') return 'palette';
  if (e.ctrlKey || e.metaKey || e.typing) return null;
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
