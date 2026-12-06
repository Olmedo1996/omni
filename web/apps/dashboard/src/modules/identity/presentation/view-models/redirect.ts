// Where to go after login. Only internal paths: an absolute or protocol-relative URL in
// ?redirect= would turn the login page into an open redirect.

const FALLBACK = '/';

export function safeRedirect(value: unknown): string {
  if (typeof value !== 'string' || value === '') return FALLBACK;
  // One leading slash, not "//host" or "/\host" (browsers treat both as another origin).
  if (!value.startsWith('/') || value.startsWith('//') || value.startsWith('/\\')) return FALLBACK;
  // No control characters or backslashes anywhere (some browsers normalise them into "/").
  for (const ch of value) {
    const c = ch.charCodeAt(0);
    if (c < 0x20 || c === 0x7f || ch === '\\') return FALLBACK;
  }
  // Back to /login would loop.
  if (value === '/login' || value.startsWith('/login?') || value.startsWith('/login#')) return FALLBACK;
  return value;
}
