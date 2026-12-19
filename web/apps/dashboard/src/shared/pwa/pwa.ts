// The installable panel (spec 0030 §9.1): the service worker, the browser's offer to install and
// the news of a new version. Tiny on purpose: it runs in the initial load (ADR-0023); what draws it
// lives in the shell, a lazy chunk.

/** The event Chrome, Edge and Android fire when the panel can be installed. */
interface InstallPrompt extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

let installPrompt: InstallPrompt | null = null;
let waiting: ServiceWorker | null = null;
const listeners = new Set<() => void>();
const notify = () => {
  for (const l of listeners) l();
};

/** Calls `l` whenever the install offer or the waiting version changes; returns the unsubscribe. */
export function subscribePwa(l: () => void): () => void {
  listeners.add(l);
  return () => listeners.delete(l);
}

export const canInstall = (): boolean => installPrompt !== null;
export const hasUpdate = (): boolean => waiting !== null;

/** Shows the browser's install dialog; the offer goes away whatever the person chooses. */
export async function install(): Promise<void> {
  const p = installPrompt;
  if (!p) return;
  installPrompt = null;
  notify();
  await p.prompt();
}

/** Asks the waiting version to take over; the page reloads when it does. */
export function applyUpdate(): void {
  waiting?.postMessage({ type: 'SKIP_WAITING' });
}

/** iPhone and iPad install from Share → Add to Home Screen; nothing to do once installed. */
export function iosInstallable(): boolean {
  const ios =
    /iphone|ipad|ipod/i.test(navigator.userAgent) ||
    (navigator.maxTouchPoints > 1 && /macintosh/i.test(navigator.userAgent));
  const standalone =
    window.matchMedia?.('(display-mode: standalone)').matches ||
    (navigator as { standalone?: boolean }).standalone === true;
  return ios && !standalone;
}

function track(reg: ServiceWorkerRegistration) {
  const found = (w: ServiceWorker | null) => {
    // A first install has no controller: nothing old to replace.
    if (w && navigator.serviceWorker.controller) {
      waiting = w;
      notify();
    }
  };
  found(reg.waiting);
  reg.addEventListener('updatefound', () => {
    const w = reg.installing;
    w?.addEventListener('statechange', () => {
      if (w.state === 'installed') found(w);
    });
  });
}

/** Registers the service worker and listens for the install offer (main.tsx, once). */
export function startPwa(): void {
  window.addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault();
    installPrompt = e as InstallPrompt;
    notify();
  });
  window.addEventListener('appinstalled', () => {
    installPrompt = null;
    notify();
  });
  if (!('serviceWorker' in navigator)) return;
  let reloading = false;
  navigator.serviceWorker.addEventListener('controllerchange', () => {
    if (reloading || !waiting) return;
    reloading = true;
    window.location.reload();
  });
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').then(track, () => undefined);
  });
}
