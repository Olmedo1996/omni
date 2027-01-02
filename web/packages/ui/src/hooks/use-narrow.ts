import { useSyncExternalStore } from 'react';

/** Below Tailwind's `lg` breakpoint, where the inbox has no room for the contact panel. */
const BELOW_LG = '(max-width: 1023.98px)';

function subscribe(listener: () => void): () => void {
  const query = window.matchMedia(BELOW_LG);
  query.addEventListener('change', listener);
  return () => query.removeEventListener('change', listener);
}

/** Whether the screen is narrower than `lg` (spec 0070), right from the first render. */
export function useBelowLg(): boolean {
  return useSyncExternalStore(subscribe, () => window.matchMedia(BELOW_LG).matches);
}
