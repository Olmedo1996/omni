// Written by hand (the only exception in this package): Orval's `override.mutator` makes every
// generated function call customFetch, so credentials and CSRF live in one place (spec 0003).
//
// - credentials: 'same-origin' sends the session cookie (HttpOnly) with every request.
// - Requests that change data copy the CSRF cookie (readable by our JavaScript only) into the
//   X-CSRF-Token header. The backend compares it with an HMAC of the session.

const CSRF_COOKIES = ['__Host-omni_csrf', 'omni_csrf'];
const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS']);

/** The CSRF token from document.cookie, or null (no session, or no DOM). */
export function readCsrfToken(cookie: string = typeof document === 'undefined' ? '' : document.cookie): string | null {
  for (const part of cookie.split(';')) {
    const [name, ...value] = part.trim().split('=');
    if (name && CSRF_COOKIES.includes(name)) return decodeURIComponent(value.join('='));
  }
  return null;
}

export async function customFetch<T>(url: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  const method = (options.method ?? 'GET').toUpperCase();
  if (!SAFE_METHODS.has(method)) {
    const token = readCsrfToken();
    if (token) headers.set('X-CSRF-Token', token);
  }
  const res = await fetch(url, { ...options, headers, credentials: 'same-origin' });
  const body = [204, 205, 304].includes(res.status) ? null : await res.text();
  const data = body ? JSON.parse(body) : undefined;
  return { data, status: res.status, headers: res.headers } as T;
}
