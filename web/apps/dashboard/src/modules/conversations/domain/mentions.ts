// Mentions in internal notes (spec 0030 §4, P2): `@` opens a list of people with access to the
// conversation; the note carries their ids and shows the names highlighted. Pure rules.

/** At most this many people in one note (as the backend). */
export const MAX_MENTIONS = 10;

export interface Mentionable {
  userId: string;
  displayName: string;
}

/** What `@` opens: where the `@` is and what follows it up to the caret. */
export interface MentionQuery {
  start: number;
  query: string;
}

/** The `@word` being typed at the caret, if any: after the start of the text or a space. */
export function mentionAt(text: string, caret: number): MentionQuery | null {
  const before = text.slice(0, caret);
  const m = /(^|\s)@([^\s@]{0,40})$/u.exec(before);
  if (!m) return null;
  return { start: caret - (m[2]?.length ?? 0) - 1, query: (m[2] ?? '').toLowerCase() };
}

/** The people whose name or email-like name starts any word with the query, at most eight. */
export function filterMentionables(people: readonly Mentionable[], query: string): Mentionable[] {
  const q = query.trim().toLowerCase();
  const out = people.filter(
    (p) =>
      q === '' ||
      p.displayName
        .toLowerCase()
        .split(/\s+/)
        .some((w) => w.startsWith(q)),
  );
  return out.slice(0, 8);
}

/** The ids of the picked people whose `@Name` is still in the text, once each, at most ten. */
export function mentionIds(body: string, picked: readonly Mentionable[]): string[] {
  const ids: string[] = [];
  for (const p of picked) {
    if (ids.length >= MAX_MENTIONS) break;
    if (!ids.includes(p.userId) && body.includes(`@${p.displayName}`)) ids.push(p.userId);
  }
  return ids;
}

/** A note's text cut into plain parts and `@Name` parts, for the names given. */
export function splitMentions(body: string, names: readonly string[]): { text: string; mention: boolean }[] {
  const tokens = [...new Set(names.filter(Boolean).map((n) => `@${n}`))].sort((a, b) => b.length - a.length);
  if (tokens.length === 0) return [{ text: body, mention: false }];
  const out: { text: string; mention: boolean }[] = [];
  let i = 0;
  let plain = '';
  while (i < body.length) {
    const hit = tokens.find((tk) => body.startsWith(tk, i));
    if (hit) {
      if (plain) out.push({ text: plain, mention: false });
      out.push({ text: hit, mention: true });
      plain = '';
      i += hit.length;
    } else {
      plain += body[i];
      i++;
    }
  }
  if (plain) out.push({ text: plain, mention: false });
  return out;
}
