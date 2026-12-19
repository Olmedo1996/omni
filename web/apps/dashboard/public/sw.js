/* Omni service worker (spec 0030 §9.1): browser pushes and installing the panel.
 * It caches only the fingerprinted build files (/assets/*), never API answers or conversation
 * data. Each build writes its own version below (vite.config.ts), so a new panel brings a new
 * worker, which waits until the panel asks it to take over. */
const VERSION = 'dev';
const ASSETS = `omni-assets-${VERSION}`;
const OFFLINE = `omni-offline-${VERSION}`;

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(OFFLINE).then((c) => c.add('/offline.html')));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== ASSETS && k !== OFFLINE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

self.addEventListener('message', (event) => {
  if (event.data?.type === 'SKIP_WAITING') self.skipWaiting();
});

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;
  if (url.pathname.startsWith('/assets/')) {
    // A fingerprinted file never changes: the copy kept is as good as the network.
    event.respondWith(
      caches.open(ASSETS).then(async (cache) => {
        const hit = await cache.match(req);
        if (hit) return hit;
        const res = await fetch(req);
        if (res.ok) cache.put(req, res.clone());
        return res;
      }),
    );
    return;
  }
  if (req.mode === 'navigate') {
    // The page itself always comes from the network; without one, a short page says so.
    event.respondWith(fetch(req).catch(() => caches.match('/offline.html', { cacheName: OFFLINE })));
  }
});

self.addEventListener('push', (event) => {
  let data = {};
  try {
    data = event.data ? event.data.json() : {};
  } catch {
    return;
  }
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windows) => {
      // The panel in view already shows the bell: no second notice (spec 0030 §5.9).
      if (windows.some((w) => w.focused && w.visibilityState === 'visible')) return undefined;
      return self.registration.showNotification(data.title || 'Omni', {
        body: data.body || '',
        tag: data.tag || undefined,
        renotify: Boolean(data.tag),
        icon: '/icons/icon-192.png',
        badge: '/icons/badge-96.png',
        data: { url: typeof data.url === 'string' && data.url.startsWith('/') ? data.url : '/' },
      });
    }),
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const url = event.notification.data?.url || '/';
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windows) => {
      const open = windows.find((w) => new URL(w.url).origin === self.location.origin);
      if (open) return open.focus().then((w) => w.navigate(url));
      return self.clients.openWindow(url);
    }),
  );
});
