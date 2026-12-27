import { useEffect } from 'react';

import { type Look, logoFor, themeCss } from '../domain/appearance';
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
export function wearAppearance(a: Look | null) {
  const css = a ? themeCss(a) : '';
  write(css);
  try {
    if (css) localStorage.setItem(STORAGE_KEY, css);
    else localStorage.removeItem(STORAGE_KEY);
  } catch {
    // Only the next load's first paint is lost.
  }
}

// The favicon of the app, which a company's own replaces while its panel is open.
let ownIcon: string | null = null;

function wearFavicon(href: string | null) {
  const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
  if (!link) return;
  ownIcon ??= link.getAttribute('href');
  const next = href ?? ownIcon;
  if (next && link.getAttribute('href') !== next) link.setAttribute('href', next);
}

/** Puts the active company's look on the panel, and takes it off without one. */
export function CompanyThemeSlot() {
  const tenant = useActiveTenant().data;
  const look = useAppearance(Boolean(tenant)).data;
  useEffect(() => {
    if (tenant === null) {
      wearAppearance(null);
      wearFavicon(null);
    } else if (look) {
      wearAppearance(look);
      wearFavicon(look.images?.favicon ?? null);
    }
  }, [tenant, look]);
  return null;
}

/**
 * The company's logo at the top of the menu (spec 0057 part 3): the one for the theme in use,
 * or the only one it has. Nothing without a logo.
 */
export function CompanyLogoSlot() {
  const tenant = useActiveTenant().data;
  const images = useAppearance(Boolean(tenant)).data?.images;
  const light = logoFor(images, false);
  const dark = logoFor(images, true);
  if (!tenant || !light || !dark) return null;
  const cls = 'h-7 w-auto max-w-full object-contain object-left';
  // The name is next to it, in the company block: the image is decoration.
  return light === dark ? (
    <img src={light} alt="" className={cls} />
  ) : (
    <>
      <img src={light} alt="" className={`${cls} dark:hidden`} />
      <img src={dark} alt="" className={`${cls} hidden dark:block`} />
    </>
  );
}
