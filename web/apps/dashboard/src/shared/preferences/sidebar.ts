// Whether the menu is collapsed (spec 0006 §5.6): it lives on this device only.
import { useSyncExternalStore } from 'react';

import { onPreferenceChange, readPreference, writePreference } from './storage';

const STATES = ['open', 'collapsed'] as const;
const listeners = new Set<() => void>();

const isOpen = () => readPreference('omni.sidebar', STATES) !== 'collapsed';

function setOpen(open: boolean): void {
  writePreference('omni.sidebar', open ? 'open' : 'collapsed');
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  const stop = onPreferenceChange('omni.sidebar', listener);
  return () => {
    listeners.delete(listener);
    stop();
  };
}

export function useSidebarOpen(): [boolean, (open: boolean) => void] {
  return [useSyncExternalStore(subscribe, isOpen), setOpen];
}
