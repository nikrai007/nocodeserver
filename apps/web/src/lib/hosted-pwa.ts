import { hostedAuthEnabled } from "@/src/lib/hosted-auth";

const workerPath = "/ncs-hosted-sw.js";
// This version creates no caches. Only this reserved NCS namespace may be
// removed during upgrades or logout; unrelated origin applications are untouched.
export async function clearHostedCaches() {
  if (typeof caches === "undefined") return;
  const names = await caches.keys();
  await Promise.all(names.filter(name => name.startsWith("ncs-hosted-")).map(name => caches.delete(name)));
}

export async function configureHostedPWA() {
  if (typeof window === "undefined" || !("serviceWorker" in navigator)) return;
  const registrations = await navigator.serviceWorker.getRegistrations();
  if (hostedAuthEnabled() && window.location.protocol === "https:") {
    const root = new URL("/", window.location.origin).href;
    if (registrations.some(registration => registration.scope === root &&
      [registration.active, registration.waiting, registration.installing].some(worker => worker && worker.scriptURL !== new URL(workerPath, root).href))) return;
    await navigator.serviceWorker.register(workerPath, { scope: "/", updateViaCache: "none" });
    await clearHostedCaches();
    return;
  }
  await Promise.all(registrations.filter(registration => {
    const worker = registration.active ?? registration.waiting ?? registration.installing;
    return worker?.scriptURL === new URL(workerPath, window.location.origin).href;
  }).map(registration => registration.unregister()));
  await clearHostedCaches();
}
