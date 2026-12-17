// Entry of sdk.js. The install snippet defines window.Omni with a queue (q) of the calls made
// before this script arrived; they run here, in order, on the real object.

import { createOmni, type Omni } from './loader';

type Stub = { q?: [keyof Omni, ArrayLike<unknown>][] };

declare global {
  interface Window {
    Omni?: Omni & Stub;
  }
}

const script = document.currentScript as HTMLScriptElement | null;
const stub = window.Omni;
const omni = createOmni(window, script?.src ?? '');
window.Omni = omni;
for (const [method, args] of stub?.q ?? []) {
  const fn = omni[method] as ((...a: unknown[]) => void) | undefined;
  if (typeof fn === 'function') fn(...Array.from(args));
}
