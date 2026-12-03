"use strict";

// Zero CacheStorage writes. Authenticated HTML, API responses and files are
// network-only; this public fallback contains no account or workspace state.
const offlineHTML = '<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Connection required — NoCode Server</title><body><main><h1>Connection required</h1><p>NoCode Server needs a connection to verify your session. Your workspace is unavailable offline.</p><p><a href="/">Retry connection</a></p></main></body></html>';

self.addEventListener("install", event => { event.waitUntil(self.skipWaiting()); });
self.addEventListener("activate", event => { event.waitUntil(self.clients.claim()); });
self.addEventListener("fetch", event => {
  const request = event.request;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  const navigation = request.mode === "navigate";
  // Public assets retain normal HTTP caching. No response enters CacheStorage.
  if (!navigation && !url.pathname.startsWith("/api/") && !url.pathname.startsWith("/ws/")) return;
  event.respondWith(fetch(request, { cache: "no-store" }).catch(error => {
    if (!navigation) throw error;
    return new Response(offlineHTML, { status: 503, headers: {
      "Content-Type": "text/html; charset=utf-8", "Cache-Control": "no-store",
      "Content-Security-Policy": "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'",
    } });
  }));
});
