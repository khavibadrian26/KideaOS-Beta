// SPDX-License-Identifier: Apache-2.0

const CACHE_NAME = 'kideaos-shell-v3';
const SHELL_ASSETS = [
  '/',
  '/manifest.json',
  '/favicon.ico',
  '/favicon-16x16.png',
  '/favicon-32x32.png',
  '/apple-touch-icon.png',
  '/android-chrome-192x192.png',
  '/android-chrome-512x512.png',
];

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(CACHE_NAME)
      .then((cache) => cache.addAll(SHELL_ASSETS).catch(() => undefined))
      .then(() => self.skipWaiting())
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys.filter((key) => key !== CACHE_NAME).map((key) => caches.delete(key))
        )
      )
      .then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  // Never cache live API, SSE telemetry/job streams, or reverse-proxied apps.
  if (
    url.pathname.startsWith('/api/') ||
    url.pathname.startsWith('/app-proxy/')
  ) {
    return;
  }
  const accept = request.headers.get('accept') || '';
  if (accept.includes('text/event-stream')) {
    return;
  }

  // Navigation requests use network-first so auth state and updates are always fresh.
  if (request.mode === 'navigate') {
    event.respondWith(
      fetch(request)
        .then((response) => {
          if (response && response.ok && response.type === 'basic') {
            const copy = response.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put('/', copy)).catch(() => undefined);
          }
          return response;
        })
        .catch(async () => {
          const cached = await caches.match('/');
          if (cached) return cached;
          return new Response(
            '<!doctype html><html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>KideaOS Offline</title><style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b111e;color:#f8fafc;font-family:system-ui,sans-serif;padding:24px;text-align:center}main{max-width:360px;background:rgba(24,32,48,.85);border:1px solid rgba(255,255,255,.14);border-radius:16px;padding:24px}button{margin-top:16px;background:#0084ff;color:#fff;border:0;border-radius:10px;padding:10px 18px;font-weight:600;cursor:pointer}</style></head><body><main><h1>Server KideaOS Belum Terjangkau</h1><p>Pastikan HP Anda tersambung ke Wi-Fi yang sama, Tailscale, atau Tunnel KideaOS.</p><button onclick="location.reload()">Coba Hubungkan Lagi</button></main></body></html>',
            { status: 503, headers: { 'Content-Type': 'text/html; charset=utf-8' } }
          );
        })
    );
    return;
  }

  // Hashed Vite assets, bundled catalog icons, and brand WebP assets can be served cache-first safely.
  if (url.pathname.startsWith('/assets/') || url.pathname.startsWith('/catalog-icons/') || url.pathname.startsWith('/brand/')) {
    event.respondWith(
      caches.match(request).then((cached) => {
        if (cached) return cached;
        return fetch(request).then((response) => {
          if (response && response.ok && response.type === 'basic') {
            const copy = response.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put(request, copy)).catch(() => undefined);
          }
          return response;
        });
      })
    );
  }
});
