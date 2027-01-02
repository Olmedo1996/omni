// How a reply carries the person's signature (spec 0080). Plain data: no framework, no HTTP.
// The signature itself is kept by the replies module; the page passes it in.

export interface ComposerSignature {
  /** Empty when the person has none. */
  body: string;
  /** Where the composer starts with it on: mail inboxes, every channel or none. */
  defaultOn: 'email' | 'all' | 'none';
}

/** Whether the composer starts signed in a conversation of this kind (mail or not). */
export function signsByDefault(s: ComposerSignature | undefined, email: boolean): boolean {
  if (!s || s.body.trim() === '') return false;
  return s.defaultOn === 'all' || (s.defaultOn === 'email' && email);
}

/**
 * The text that goes: the reply, a blank line and the signature. Nothing is added to an empty
 * reply. In Markdown each line of the signature ends in a hard break, so it keeps its lines.
 */
export function withSignature(body: string, signature: string, markdown = false): string {
  const text = body.trimEnd();
  const sig = signature.trim();
  if (text === '' || sig === '') return text;
  return `${text}\n\n${markdown ? sig.split('\n').join('  \n') : sig}`;
}

/** The characters the signature adds to a reply (the blank line included), 0 without one. */
export function signatureLength(signature: string, markdown = false): number {
  const sig = signature.trim();
  if (sig === '') return 0;
  return 2 + (markdown ? sig.split('\n').join('  \n').length : sig.length);
}
