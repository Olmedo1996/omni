import '@testing-library/jest-dom/vitest';
import { cleanup, configure } from '@testing-library/react';
import { afterEach } from 'vitest';

import i18n from '@/shared/i18n';
import { clearMemoryPreferences } from '@/shared/preferences/storage';

import { setNarrowScreen, setSystemDark } from './browser-apis';

// jsdom announces en-US; the tests read the interface in Spanish unless they change it.
Object.defineProperty(navigator, 'languages', { value: ['es-ES'], configurable: true });
await i18n.changeLanguage('es');

// findBy*/waitFor wait 1 s by default: too little when the machine or the CI runner is busy
// (the suite renders whole pages with the router). Waiting longer costs nothing when it passes.
configure({ asyncUtilTimeout: 5000 });

// Vitest runs without globals, so Testing Library cannot register its own cleanup.
afterEach(async () => {
  cleanup();
  localStorage.clear();
  clearMemoryPreferences();
  setSystemDark(false);
  setNarrowScreen(false);
  document.documentElement.className = '';
  await i18n.changeLanguage('es');
});

// jsdom has no scrolling; the router restores scroll on navigation.
window.scrollTo = () => {};
