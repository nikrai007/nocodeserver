// @vitest-environment-options {"url":"https://ncs.example"}
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import { afterEach, expect, it, vi } from "vitest";
import { clearHostedCaches, configureHostedPWA } from "./hosted-pwa";
import { clearInjectedDesktopConfig, setInjectedDesktopConfig } from "./runtime/config";

afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); clearInjectedDesktopConfig(); });

it("registers only the hosted HTTPS worker and removes only owned caches", async () => {
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
  const register = vi.fn().mockResolvedValue({});
  const remove = vi.fn();
  vi.stubGlobal("navigator", { serviceWorker: { register, getRegistrations: async () => [] } });
  vi.stubGlobal("caches", { keys: async () => ["another-app", "ncs-hosted-old"], delete: remove });
  await configureHostedPWA();
  expect(register).toHaveBeenCalledWith("/ncs-hosted-sw.js", { scope: "/", updateViaCache: "none" });
  expect(remove).toHaveBeenCalledExactlyOnceWith("ncs-hosted-old");
});

it("leaves unrelated registrations and cache names untouched in desktop and unset modes", async () => {
  const own = vi.fn(); const other = vi.fn(); const register = vi.fn();
  vi.stubGlobal("navigator", { serviceWorker: { register, getRegistrations: async () => [
    { active: { scriptURL: "https://ncs.example/ncs-hosted-sw.js" }, unregister: own },
    { active: { scriptURL: "https://ncs.example/other-worker.js" }, unregister: other },
  ] } });
  vi.stubGlobal("caches", { keys: async () => [], delete: vi.fn() });
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "");
  await configureHostedPWA();
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
  setInjectedDesktopConfig({ mode: "desktop", apiOrigin: "http://127.0.0.1:43127", localAuthToken: "test-only", status: "ready" });
  await configureHostedPWA();
  expect(own).toHaveBeenCalledTimes(2);
  expect(other).not.toHaveBeenCalled();
  expect(register).not.toHaveBeenCalled();
});

it("network-fetches private data without storing it and returns only public offline navigation HTML", async () => {
  const listeners: Record<string, (event: { request: { url: string; mode: string }; respondWith: (response: Promise<Response>) => void }) => void> = {};
  const fetcher = vi.fn().mockRejectedValue(new Error("offline"));
  const source = readFileSync("public/ncs-hosted-sw.js", "utf8");
  runInNewContext(source, {
    self: { location: { origin: "https://ncs.example" }, addEventListener: (name: string, listener: typeof listeners[string]) => { listeners[name] = listener; } },
    URL, Response, fetch: fetcher,
    // Any cache use by the worker fails this test, including read-through caches.
    caches: new Proxy({}, { get() { throw new Error("CacheStorage forbidden"); } }),
  });
  let response!: Promise<Response>;
  const respondWith = (value: Promise<Response>) => { response = value; };
  listeners.fetch({ request: { url: "https://ncs.example/", mode: "navigate" }, respondWith });
  const offline = await response;
  expect(offline.status).toBe(503);
  expect(await offline.text()).toContain("Your workspace is unavailable offline");
  expect(offline.headers.get("Cache-Control")).toBe("no-store");
  expect(fetcher.mock.lastCall?.[1]).toEqual({ cache: "no-store" });
  listeners.fetch({ request: { url: "https://ncs.example/api/files/download", mode: "cors" }, respondWith });
  await expect(response).rejects.toThrow("offline");
  const unused = vi.fn();
  listeners.fetch({ request: { url: "https://ncs.example/_next/static/chunk.js", mode: "cors" }, respondWith: unused });
  listeners.fetch({ request: { url: "https://other.example/", mode: "navigate" }, respondWith: unused });
  expect(unused).not.toHaveBeenCalled();
});

it("logout cleanup never touches caches outside the reserved namespace", async () => {
  const remove = vi.fn();
  vi.stubGlobal("caches", { keys: async () => ["workbox-other", "ncs-hosted-v1", "ncs-desktop"], delete: remove });
  await clearHostedCaches();
  expect(remove).toHaveBeenCalledExactlyOnceWith("ncs-hosted-v1");
});

it("does not replace another application's root worker", async () => {
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
  const register = vi.fn();
  vi.stubGlobal("navigator", { serviceWorker: { register, getRegistrations: async () => [
    { scope: "https://ncs.example/", active: { scriptURL: "https://ncs.example/other-worker.js" } },
  ] } });
  await configureHostedPWA();
  expect(register).not.toHaveBeenCalled();
});
