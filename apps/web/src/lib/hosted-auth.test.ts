import { afterEach, describe, expect, it, vi } from "vitest";
import { ACTIVITY_INTERVAL_MS, AUTH_EXPIRED_EVENT, createActivityGate, hostedAuthEnabled, hostedURL, notifySessionExpired, setVerifiedOwner } from "@/src/lib/hosted-auth";
import { clearInjectedDesktopConfig, setInjectedDesktopConfig } from "@/src/lib/runtime/config";

afterEach(() => { setVerifiedOwner(null); clearInjectedDesktopConfig(); vi.unstubAllEnvs(); });

it("binds asynchronous expiry to its owner while retaining explicit boundary expiry", () => {
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
  const expired = vi.fn(); window.addEventListener(AUTH_EXPIRED_EVENT, expired);
  try {
    setVerifiedOwner("bob");
    notifySessionExpired("alice"); notifySessionExpired(null);
    expect(expired).not.toHaveBeenCalled();
    notifySessionExpired("bob"); notifySessionExpired();
    expect(expired).toHaveBeenCalledTimes(2);
  } finally { window.removeEventListener(AUTH_EXPIRED_EVENT, expired); }
});

describe("hosted authentication opt-in", () => {
  it("defaults off and always bypasses desktop", () => {
    expect(hostedAuthEnabled("web", "")).toBe(false);
    expect(hostedAuthEnabled("web", "oidc")).toBe(true);
    expect(hostedAuthEnabled("desktop", "oidc")).toBe(false);
    vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
    setInjectedDesktopConfig({ mode: "desktop", apiOrigin: "http://127.0.0.1:43127", localAuthToken: "test-only", status: "ready" });
    expect(hostedAuthEnabled()).toBe(false);
  });
  it("requires HTTPS and exact same-origin API resolution", () => {
    expect(hostedURL("/api/servers", "https://ncs.example")).toBe("https://ncs.example/api/servers");
    expect(hostedURL("https://ncs.example/api/files", "https://ncs.example", "https://ncs.example/")).toBe("https://ncs.example/api/files");
    for (const target of ["https://other.example/api", "//other.example/api", "http://ncs.example/api", "https://name@ncs.example/api", "/api#fragment", "\\\\other.example/api"]) {
      expect(() => hostedURL(target, "https://ncs.example")).toThrow();
    }
    expect(() => hostedURL("/api", "http://localhost:3000")).toThrow();
    expect(() => hostedURL("/api", "https://ncs.example", "https://other.example")).toThrow();
  });
});

it("renews only on throttled trusted visible input, never polling or output", () => {
  let now = 0;
  const send = vi.fn();
  const gate = createActivityGate(send, () => now);
  for (const type of ["keydown", "pointerdown", "wheel", "touchstart"]) gate.input({ type, isTrusted: false }, true);
  for (const type of ["message", "visibilitychange", "mousemove", "poll", "output"]) gate.input({ type, isTrusted: true }, true);
  gate.input({ type: "keydown", isTrusted: true }, false);
  expect(send).not.toHaveBeenCalled();
  gate.input({ type: "keydown", isTrusted: true }, true);
  gate.input({ type: "pointerdown", isTrusted: true }, true);
  expect(send).toHaveBeenCalledTimes(1);
  now = ACTIVITY_INTERVAL_MS;
  gate.input({ type: "wheel", isTrusted: true }, true);
  expect(send).toHaveBeenCalledTimes(2);
  now += ACTIVITY_INTERVAL_MS;
  gate.suppress();
  gate.input({ type: "touchstart", isTrusted: true }, true);
  expect(send).toHaveBeenCalledTimes(2);
});
