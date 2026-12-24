import { useSyncExternalStore } from 'react';

import type { AiSource, ComposerOffer } from '../components/composer';

// What the panel offers the composer of the same conversation (the copilot's «Usar», spec 0041):
// the two live in different columns of the inbox, so the offer goes through this small store.
const offers = new Map<string, ComposerOffer>();
const listeners = new Set<() => void>();
let next = 1;

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** Proposes a text to the composer of a conversation, as the AI menu does. */
export function offerToComposer(conversationId: string, text: string, sources: AiSource[]) {
  offers.set(conversationId, { key: next++, text, sources });
  for (const l of listeners) l();
}

/** The latest text offered to the composer of a conversation, or null. */
export function useComposerOffer(conversationId: string): ComposerOffer | null {
  return useSyncExternalStore(subscribe, () => offers.get(conversationId) ?? null);
}
