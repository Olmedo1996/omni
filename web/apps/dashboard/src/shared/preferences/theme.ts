// Light, dark or the system's (spec 0006 §5.6): it lives on this device only.
import { useSyncExternalStore } from 'react';

import { onPreferenceChange, readPreference, writePreference } from './storage';

export const THEMES = ['light', 'dark', 'system'] as const;
export type Theme = (typeof THEMES)[number];

const systemDark = () => window.matchMedia('(prefers-color-scheme: dark)');
const listeners = new Set<() => void>();

export const storedTheme = (): Theme => readPreference('omni.theme', THEMES) ?? 'system';

function applyTheme(): void {
  const theme = storedTheme();
  const dark = theme === 'dark' || (theme === 'system' && systemDark().matches);
  document.documentElement.classList.toggle('dark', dark);
  document.documentElement.style.colorScheme = dark ? 'dark' : 'light';
}

function sync(): void {
  applyTheme();
  for (const listener of listeners) listener();
}

export function setTheme(theme: Theme): void {
  writePreference('omni.theme', theme);
  sync();
}

/** Keeps the page in step with the system and with other tabs. Returns how to stop. */
export function watchTheme(): () => void {
  const system = systemDark();
  system.addEventListener('change', sync);
  const stopStorage = onPreferenceChange('omni.theme', sync);
  applyTheme();
  return () => {
    system.removeEventListener('change', sync);
    stopStorage();
  };
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useTheme(): [Theme, (theme: Theme) => void] {
  return [useSyncExternalStore(subscribe, storedTheme), setTheme];
}
