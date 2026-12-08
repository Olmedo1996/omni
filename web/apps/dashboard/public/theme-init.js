// Paints the chosen theme before the app loads, on every page (spec 0006 §5.7). A classic file,
// not inline, so that a future Content-Security-Policy stays simple. Same rule as
// src/shared/preferences/theme.ts.
(() => {
  let stored = null;
  try {
    stored = localStorage.getItem('omni.theme');
  } catch {
    // Blocked storage: follow the system.
  }
  const dark = stored === 'dark' || (stored !== 'light' && window.matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.classList.toggle('dark', dark);
  document.documentElement.style.colorScheme = dark ? 'dark' : 'light';
})();
