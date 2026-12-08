/// <reference types="@sveltejs/kit" />
/// <reference lib="webworker" />

import { base, build, files, prerendered, version } from "$service-worker";

const sw = self as unknown as ServiceWorkerGlobalScope;
const CACHE_NAME = `paisa-cache-${version}`;
const PRECACHE_ASSETS = [...build, ...files, ...prerendered];
const PRECACHE_SET = new Set(PRECACHE_ASSETS);

function isBypassPath(pathname: string): boolean {
  const apiPrefix = `${base}/api/`;
  const connectPrefix = `${base}/connect/`;
  const v1Prefix = `${base}/v1/`;
  return (
    pathname.startsWith("/api/") ||
    pathname.startsWith("/connect/") ||
    pathname.startsWith(apiPrefix) ||
    pathname.startsWith(connectPrefix) ||
    pathname.startsWith(v1Prefix)
  );
}

sw.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(CACHE_NAME)
      .then((cache) => cache.addAll(PRECACHE_ASSETS))
      .then(() => sw.skipWaiting())
  );
});

sw.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k)))
      )
      .then(() => sw.clients.claim())
  );
});

sw.addEventListener("fetch", (event) => {
  const req = event.request;
  if (req.method !== "GET") return;

  const url = new URL(req.url);
  if (url.origin !== sw.location.origin) return;
  if (isBypassPath(url.pathname)) return;

  // Serve precached static assets cache-first
  if (PRECACHE_SET.has(url.pathname)) {
    event.respondWith(caches.match(req).then((cached) => cached || fetch(req)));
    return;
  }

  // App-shell navigation: network-first, fallback to cached index.html when offline
  if (req.mode === "navigate") {
    event.respondWith(
      fetch(req)
        .then((res) => {
          if (res.ok) {
            const copy = res.clone();
            void caches.open(CACHE_NAME).then((cache) => cache.put(req, copy));
          }
          return res;
        })
        .catch(async () => {
          const cache = await caches.open(CACHE_NAME);
          const fallbackUrl = `${base || ""}/index.html`;
          return (
            (await cache.match(req)) ||
            (await cache.match(fallbackUrl)) ||
            (await cache.match(`${base || ""}/`)) ||
            new Response("Offline", { status: 503, statusText: "Offline" })
          );
        })
    );
  }
});
