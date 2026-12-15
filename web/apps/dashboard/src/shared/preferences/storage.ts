// Preferences of this device (spec 0006 §5): language, theme and collapsed menu, plus whether the
// inbox opens the next conversation after resolving one (spec 0026 §4); nothing else.
// localStorage may be blocked or full: the value then lives in memory while the tab does.
export type PreferenceKey = 'omni.locale' | 'omni.theme' | 'omni.sidebar' | 'omni.nextOnResolve';

const memory = new Map<PreferenceKey, string>();

/** The stored value, or null when there is none or it is not one of `allowed`. */
export function readPreference<T extends string>(key: PreferenceKey, allowed: readonly T[]): T | null {
  let value = memory.get(key) ?? null;
  try {
    value ??= localStorage.getItem(key);
  } catch {
    // Blocked storage: only what this tab wrote.
  }
  return allowed.find((candidate) => candidate === value) ?? null;
}

export function writePreference(key: PreferenceKey, value: string): void {
  try {
    localStorage.setItem(key, value);
    memory.delete(key);
  } catch {
    memory.set(key, value);
  }
}

/** Calls `listener` when another tab changes `key`. Returns how to stop. */
export function onPreferenceChange(key: PreferenceKey, listener: () => void): () => void {
  // A null key means another tab cleared the whole storage.
  const handle = (event: StorageEvent) => {
    if (event.key === key || event.key === null) listener();
  };
  window.addEventListener('storage', handle);
  return () => window.removeEventListener('storage', handle);
}

/** Only for tests: forgets what could not be written to the device. */
export function clearMemoryPreferences(): void {
  memory.clear();
}
