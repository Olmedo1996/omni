import { useSyncExternalStore } from 'react';

// Spec 0053: «Resolver» found a required attribute empty. Resolve runs from the header, the row
// menu and the palette; the one prompt the inbox shows asks for the values, through this store.

export interface ResolvePrompt {
  /** The conversation to resolve. */
  id: string;
  /** The keys of the attributes the server said are empty. */
  keys: string[];
}

let current: ResolvePrompt | null = null;
const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function set(p: ResolvePrompt | null) {
  current = p;
  for (const l of listeners) l();
}

/** Asks for the attributes required to resolve a conversation. */
export function askToResolve(id: string, keys: string[]) {
  set({ id, keys });
}

/** Closes the prompt: resolved, or the person gave up. */
export function closeResolvePrompt() {
  set(null);
}

/** The prompt to show, or null. */
export function useResolvePrompt(): ResolvePrompt | null {
  return useSyncExternalStore(subscribe, () => current);
}
