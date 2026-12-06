import { useNavigate } from '@tanstack/react-router';
import { useEffect, useRef, useState } from 'react';

/**
 * Keeps the one-time token of an email link in memory and removes it from the address bar on the
 * first render (history, screenshots and shared URLs must not carry it; spec 0003 §9).
 * `onToken` runs once with the token, also under StrictMode's double effects.
 */
export function useTokenFromUrl(urlToken: string | undefined, onToken?: (token: string) => void): string | undefined {
  const [token] = useState(urlToken);
  const navigate = useNavigate();
  const done = useRef(false);
  useEffect(() => {
    if (done.current) return;
    done.current = true;
    if (urlToken !== undefined) void navigate({ to: '.', search: {}, replace: true });
    if (token) onToken?.(token);
  }, [navigate, onToken, token, urlToken]);
  return token;
}
