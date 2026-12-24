// Which sections of the contact panel are folded (spec 0039 §9), per person on this device: one
// JSON object under one key, { userId: { section: open } }. Unknown or broken values count as
// "open", the default.
import { useCallback, useSyncExternalStore } from 'react';

import { onPreferenceChange, readRawPreference, writePreference } from './storage';

type Folds = Record<string, Record<string, boolean>>;
const listeners = new Set<() => void>();

function read(): Folds {
  try {
    const v: unknown = JSON.parse(readRawPreference('omni.panelSections') ?? '{}');
    return v && typeof v === 'object' && !Array.isArray(v) ? (v as Folds) : {};
  } catch {
    return {};
  }
}

let cache = '';
let parsed: Folds = {};
function snapshot(): Folds {
  const raw = readRawPreference('omni.panelSections') ?? '';
  if (raw !== cache) {
    cache = raw;
    parsed = read();
  }
  return parsed;
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  const stop = onPreferenceChange('omni.panelSections', listener);
  return () => {
    listeners.delete(listener);
    stop();
  };
}

/** Whether a section is open for this person, and how to change it. */
export function usePanelSection(user: string, section: string, byDefault = true): [boolean, (open: boolean) => void] {
  const folds = useSyncExternalStore(subscribe, snapshot);
  const open = folds[user]?.[section] ?? byDefault;
  const set = useCallback(
    (next: boolean) => {
      const all = read();
      all[user] = { ...all[user], [section]: next };
      writePreference('omni.panelSections', JSON.stringify(all));
      for (const l of listeners) l();
    },
    [user, section],
  );
  return [open, set];
}
