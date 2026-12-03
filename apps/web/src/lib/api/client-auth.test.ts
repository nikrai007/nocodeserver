// @vitest-environment-options {"url":"https://ncs.example"}
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { apiBlob, apiRequest } from "@/src/lib/api/client";
import { aiFetch } from "@/src/lib/ai";
import { AUTH_EXPIRED_EVENT, setVerifiedOwner } from "@/src/lib/hosted-auth";
import { clearInjectedDesktopConfig, setInjectedDesktopConfig } from "@/src/lib/runtime/config";

beforeEach(() => { vi.stubEnv("NEXT_PUBLIC_API_BASE", ""); vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc"); });
afterEach(() => { setVerifiedOwner(null); clearInjectedDesktopConfig(); vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

it("binds requests and blobs to the verified account but allows session discovery", async () => {
  const fetcher = vi.fn().mockImplementation(() => Promise.resolve(new Response("{}", { status: 200 })));
  vi.stubGlobal("fetch", fetcher);
  setVerifiedOwner("alice");
  await apiRequest("/api/servers", { method: "POST", body: "{}" });
  expect(new Headers(fetcher.mock.lastCall?.[1].headers).get("X-NCS-Expected-User")).toBe("alice");
  await apiBlob("/api/icon");
  expect(new Headers(fetcher.mock.lastCall?.[1].headers).get("X-NCS-Expected-User")).toBe("alice");
  await apiRequest("/api/auth/session", { headers: { "X-NCS-Expected-User": "alice" } });
  expect(new Headers(fetcher.mock.lastCall?.[1].headers).has("X-NCS-Expected-User")).toBe(false);
  setVerifiedOwner("bob");
  await apiRequest("/api/servers");
  expect(new Headers(fetcher.mock.lastCall?.[1].headers).get("X-NCS-Expected-User")).toBe("bob");
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "");
  await apiRequest("/api/servers");
  expect(new Headers(fetcher.mock.lastCall?.[1].headers).has("X-NCS-Expected-User")).toBe(false);
});

it("uses same-origin cookies only in hosted mode and prevents redirects", async () => {
  const fetcher = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
  vi.stubGlobal("fetch", fetcher);
  await apiRequest("/api/servers", { credentials: "include", redirect: "follow" });
  expect(fetcher).toHaveBeenCalledWith("https://ncs.example/api/servers", expect.objectContaining({ credentials: "same-origin", redirect: "error" }));
  fetcher.mockResolvedValue(new Response("image", { status: 200 }));
  await apiBlob("/api/icon");
  expect(fetcher).toHaveBeenLastCalledWith("https://ncs.example/api/icon", expect.objectContaining({ credentials: "same-origin", redirect: "error" }));
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "");
  fetcher.mockResolvedValue(new Response("{}", { status: 200 }));
  await apiRequest("/api/servers");
  expect(fetcher.mock.lastCall?.[1].credentials).toBe("omit");
});

it("rejects foreign origins before sending a credentialed request", async () => {
  const fetcher = vi.fn(); vi.stubGlobal("fetch", fetcher);
  await expect(apiRequest("https://foreign.example/api")).rejects.toThrow();
  vi.stubEnv("NEXT_PUBLIC_API_BASE", "https://foreign.example");
  await expect(apiBlob("/api/icon")).rejects.toThrow();
  expect(fetcher).not.toHaveBeenCalled();
});

it("signals hosted 401 but not service errors or desktop 401", async () => {
  const expired = vi.fn(); window.addEventListener(AUTH_EXPIRED_EVENT, expired);
  try {
    const fetcher = vi.fn().mockImplementation(() => Promise.resolve(new Response("{}", { status: 401 })));
    vi.stubGlobal("fetch", fetcher);
    await expect(apiRequest("/api/servers")).rejects.toThrow();
    await expect(apiBlob("/api/icon")).rejects.toThrow();
    expect(expired).toHaveBeenCalledTimes(2);
    fetcher.mockImplementation(() => Promise.resolve(new Response("{}", { status: 503 })));
    await expect(apiRequest("/api/servers")).rejects.toThrow();
    expect(expired).toHaveBeenCalledTimes(2);
    setInjectedDesktopConfig({ mode: "desktop", apiOrigin: "http://127.0.0.1:43127", localAuthToken: "test-only", status: "ready" });
    fetcher.mockImplementation(() => Promise.resolve(new Response("{}", { status: 401 })));
    await expect(apiRequest("/api/servers")).rejects.toThrow();
    expect(fetcher.mock.lastCall?.[1].credentials).toBe("omit");
    expect(new Headers(fetcher.mock.lastCall?.[1].headers).get("X-NCS-Local-Token")).toBe("test-only");
    expect(expired).toHaveBeenCalledTimes(2);
  } finally { window.removeEventListener(AUTH_EXPIRED_EVENT, expired); }
});

it("ignores late 401 responses belonging to a different or initially unknown account", async () => {
  const expired = vi.fn(); window.addEventListener(AUTH_EXPIRED_EVENT, expired);
  try {
    for (const initial of ["alice", null]) {
      for (const start of [() => apiRequest("/api/preferences"), () => apiBlob("/api/icon"), () => aiFetch("config")]) {
        let finish!: (response: Response) => void;
        vi.stubGlobal("fetch", vi.fn(() => new Promise<Response>(resolve => { finish = resolve; })));
        setVerifiedOwner(initial);
        const pending = start();
        const rejected = expect(pending).rejects.toThrow();
        setVerifiedOwner("bob");
        finish(new Response("{}", { status: 401 }));
        await rejected;
        expect(expired).not.toHaveBeenCalled();
      }
    }
  } finally { window.removeEventListener(AUTH_EXPIRED_EVENT, expired); }
});

it("leaves session-discovery 401 handling to the boundary's own generation check", async () => {
  const expired = vi.fn(); window.addEventListener(AUTH_EXPIRED_EVENT, expired);
  try {
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response("{}", { status: 401 }))));
    setVerifiedOwner("alice");
    await expect(apiRequest("/api/auth/session")).rejects.toThrow();
    await expect(apiBlob("/api/auth/session")).rejects.toThrow();
    expect(expired).not.toHaveBeenCalled();
    await expect(apiRequest("/api/servers")).rejects.toThrow();
    expect(expired).toHaveBeenCalledTimes(1);
  } finally { window.removeEventListener(AUTH_EXPIRED_EVENT, expired); }
});
