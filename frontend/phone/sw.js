// HandDrop phone shell: network-first with a tiny offline fallback.
// Files and uploads are never cached — only the page shell is.
const SHELL = ['/phone', '/phone.css', '/phone.js', '/tokens.css', '/theme.css', '/theme.js', '/i18n.js', '/i18n.langs.js', '/receive.css'];
self.addEventListener('install', (event) => {
  event.waitUntil(caches.open('handdrop-v1').then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});
self.addEventListener('activate', (event) => {
  event.waitUntil(clients.claim());
});
self.addEventListener('fetch', (event) => {
  if (event.request.method !== 'GET') return;
  event.respondWith(fetch(event.request).then((res) => {
    const copy = res.clone();
    caches.open('handdrop-v1').then((c) => c.put(event.request, copy));
    return res;
  }).catch(() => caches.match(event.request)));
});
