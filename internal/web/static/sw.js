// Service worker de Copy Count. Solo guarda el cascarón del panel (HTML, JS, idiomas, iconos)
// para que abra rápido y se pueda instalar. NUNCA toca /api/*: los datos y las sesiones
// siempre van a la red y no se guardan nunca.
// Estrategia: red primero con respaldo en caché, así tras actualizar el programa se ve la versión nueva.
const CACHE = 'cc-shell-v1';
const SHELL = ['/', '/i18n.js', '/manifest.webmanifest', '/icons/icon.svg', '/icons/icon-192.png',
  '/lang/en.json', '/lang/pt.json', '/lang/fr.json'];

self.addEventListener('install', e => {
  e.waitUntil(caches.open(CACHE).then(c => c.addAll(SHELL)).then(() => self.skipWaiting()));
});
self.addEventListener('activate', e => {
  e.waitUntil(caches.keys()
    .then(ks => Promise.all(ks.filter(k => k !== CACHE).map(k => caches.delete(k))))
    .then(() => self.clients.claim()));
});
self.addEventListener('fetch', e => {
  const r = e.request, u = new URL(r.url);
  if (r.method !== 'GET' || u.origin !== location.origin) return;
  if (u.pathname.startsWith('/api/') || u.pathname === '/sw.js') return; // datos y sesión: solo red
  e.respondWith(fetch(r).then(res => {
    if (res.ok && res.type === 'basic') { const copy = res.clone(); caches.open(CACHE).then(c => c.put(r, copy)); }
    return res;
  }).catch(() => caches.match(r, { ignoreSearch: true }).then(m => m || (r.mode === 'navigate' ? caches.match('/') : Response.error()))));
});
