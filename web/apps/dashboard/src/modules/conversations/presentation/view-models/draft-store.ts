// The text being written in each conversation, kept in this browser (spec 0039 §5): it survives
// opening another conversation or reloading, and is dropped on send or after 7 days. Only the
// text of the reply and of the note; nothing goes to the server.

const PREFIX = 'omni.draft:';
/** How long a draft nobody touched is kept. */
export const DRAFT_DAYS = 7;
const MAX_AGE = DRAFT_DAYS * 86_400_000;

export interface StoredDraft {
  message: string;
  note: string;
}

const EMPTY: StoredDraft = { message: '', note: '' };
let pruned = false;

function storage(): Storage | null {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

/** Drops the drafts older than DRAFT_DAYS; once per page load. */
function prune(s: Storage, now: number) {
  if (pruned) return;
  pruned = true;
  for (let i = s.length - 1; i >= 0; i--) {
    const key = s.key(i);
    if (!key?.startsWith(PREFIX)) continue;
    try {
      const v = JSON.parse(s.getItem(key) ?? '') as { at?: unknown };
      if (typeof v.at !== 'number' || now - v.at > MAX_AGE) s.removeItem(key);
    } catch {
      s.removeItem(key);
    }
  }
}

/** The draft of a conversation, or empty texts. */
export function readDraft(key: string, now = Date.now()): StoredDraft {
  const s = storage();
  if (!s) return EMPTY;
  prune(s, now);
  try {
    const v = JSON.parse(s.getItem(PREFIX + key) ?? 'null') as Partial<StoredDraft & { at: number }> | null;
    if (!v || typeof v.at !== 'number' || now - v.at > MAX_AGE) return EMPTY;
    return {
      message: typeof v.message === 'string' ? v.message : '',
      note: typeof v.note === 'string' ? v.note : '',
    };
  } catch {
    return EMPTY;
  }
}

/** Keeps the draft; an empty one is removed. A full or blocked storage keeps nothing. */
export function writeDraft(key: string, draft: StoredDraft, now = Date.now()): void {
  const s = storage();
  if (!s) return;
  try {
    if (draft.message === '' && draft.note === '') s.removeItem(PREFIX + key);
    else s.setItem(PREFIX + key, JSON.stringify({ ...draft, at: now }));
  } catch {
    // Full storage: the draft lives only while the composer is open.
  }
}

/** Only for tests: prune again on the next read. */
export function resetDraftPrune(): void {
  pruned = false;
}
