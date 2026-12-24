// Whether the thread shows what happened to the conversation between its messages (spec 0039).
// On by default; it lives on this device only, like the other inbox preferences.
import { useSyncExternalStore } from 'react';

import { onPreferenceChange, readPreference, writePreference } from './storage';

const STATES = ['on', 'off'] as const;
const listeners = new Set<() => void>();

export const isShowActivity = () => readPreference('omni.showActivity', STATES) !== 'off';

function setShowActivity(on: boolean): void {
  writePreference('omni.showActivity', on ? 'on' : 'off');
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  const stop = onPreferenceChange('omni.showActivity', listener);
  return () => {
    listeners.delete(listener);
    stop();
  };
}

export function useShowActivity(): [boolean, (on: boolean) => void] {
  return [useSyncExternalStore(subscribe, isShowActivity), setShowActivity];
}
