// Whether resolving the open conversation opens the next one (spec 0026 §4). On by default; it
// lives on this device only (§15, question 5).
import { useSyncExternalStore } from 'react';

import { onPreferenceChange, readPreference, writePreference } from './storage';

const STATES = ['on', 'off'] as const;
const listeners = new Set<() => void>();

export const isNextOnResolve = () => readPreference('omni.nextOnResolve', STATES) !== 'off';

function setNextOnResolve(on: boolean): void {
  writePreference('omni.nextOnResolve', on ? 'on' : 'off');
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  const stop = onPreferenceChange('omni.nextOnResolve', listener);
  return () => {
    listeners.delete(listener);
    stop();
  };
}

export function useNextOnResolve(): [boolean, (on: boolean) => void] {
  return [useSyncExternalStore(subscribe, isNextOnResolve), setNextOnResolve];
}
