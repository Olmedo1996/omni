import { useEffect } from 'react';

import { type Appearance, themeCss } from '../domain/appearance';
import { useActiveTenant, useAppearance } from './hooks/queries';

const STYLE_ID = 'omni-company-theme';
const STORAGE_KEY = 'omni.appearance';

function write(css: string) {
  let el = document.getElementById(STYLE_ID);
  if (!css) {
    el?.remove();
    return;
  }
  if (!el) {
    el = document.createElement('style');
    el.id = STYLE_ID;
    document.head.append(el);
  }
  el.textContent = css;
}

/**
 * Wears the look saved on this device before the first paint (spec 0057 §9), so the panel does
 * not flash Omni's colours; the shell then puts the company's current one.
 */
export function applyStoredAppearance() {
  try {
    const css = localStorage.getItem(STORAGE_KEY);
    if (css) write(css);
  } catch {
    // Without storage the shell's look arrives a moment later.
  }
}

/** Puts the look on the page and keeps it for the next load. */
export function wearAppearance(a: Omit<Appearance, 'version'> | null) {
  const css = a ? themeCss(a) : '';
  write(css);
  try {
    if (css) localStorage.setItem(STORAGE_KEY, css);
    else localStorage.removeItem(STORAGE_KEY);
  } catch {
    // Only the next load's first paint is lost.
  }
}

/** Puts the active company's look on the panel, and takes it off without one. */
export function CompanyThemeSlot() {
  const tenant = useActiveTenant().data;
  const look = useAppearance(Boolean(tenant)).data;
  useEffect(() => {
    if (tenant === null) wearAppearance(null);
    else if (look) wearAppearance(look);
  }, [tenant, look]);
  return null;
}
