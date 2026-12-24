// HandDrop phone shell: network-first with a tiny offline fallback.
// Only the page shell and its assets are cached. API answers, uploads,
// transferred files and error pages always go straight to the network.
const CACHE = 'handdrop-phone-v2';
const SHELL = [
  '/phone',
  '/phone.css',
  '/phone.js',
  '/tokens.css',
  '/theme.css',
  '/theme.js',
  '/i18n.js',
  '/i18n.langs.js',
  '/receive.css',
  '/hand.png',
  '/icon.png',
  '/icon-192.png',
];
self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});
self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((key) => key !== CACHE).map((key) => caches.delete(key))))
      .then(() => self.clients.claim())
  );
});
self.addEventListener('fetch', (event) => {
  const request = event.request;
  if (request.method !== 'GET') return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  // A new build must never hide behind a cached page, and API or transfer
  // answers are personal and short-lived: none of them enter the cache.
  if (
    url.pathname.startsWith('/api/') ||
    url.pathname === '/received' ||
    url.pathname.startsWith('/received/') ||
    url.pathname.startsWith('/f/') ||
    url.pathname.startsWith('/d/') ||
    url.pathname.startsWith('/r/')
  ) {
    return;
  }
  event.respondWith(
    fetch(request)
      .then((response) => {
        if (response && response.ok) {
          const copy = response.clone();
          caches.open(CACHE).then((c) => c.put(request, copy)).catch(() => {});
        }
        return response;
      })
      .catch(async () => {
        const cached = await caches.match(request);
        if (cached) return cached;
        if (request.mode === 'navigate') {
          const shell = await caches.match('/phone');
          if (shell) return shell;
        }
        return Response.error();
      })
  );
});
