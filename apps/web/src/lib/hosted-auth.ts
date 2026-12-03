import { currentRuntime, type RuntimeMode } from "@/src/lib/runtime/mode";

export const AUTH_EXPIRED_EVENT = "nocodeserver:session-expired";
export const ACTIVITY_INTERVAL_MS = 30_000;
let verifiedOwner: string | null = null;
export function setVerifiedOwner(owner: string | null) { verifiedOwner = owner; }
export function expectedOwnerHeaders(path: string, initial?: HeadersInit) {
  const headers = new Headers(initial);
  if (!hostedAuthEnabled()) return headers;
  if (new URL(path, "https://ncs.invalid").pathname === "/api/auth/session") headers.delete("X-NCS-Expected-User");
  else if (verifiedOwner && !headers.has("X-NCS-Expected-User")) headers.set("X-NCS-Expected-User", verifiedOwner);
  return headers;
}

// Direct NEXT_PUBLIC lookup is intentional: Next freezes this opt-in at build time.
export function hostedAuthEnabled(runtime: RuntimeMode = currentRuntime(), mode = process.env.NEXT_PUBLIC_NCS_AUTH_MODE) {
  return runtime !== "desktop" && mode === "oidc";
}

export function hostedURL(path: string, pageOrigin: string, explicitBase = "") {
  const page = new URL(pageOrigin);
  const base = explicitBase ? new URL(explicitBase) : page;
  const target = new URL(path, page);
  if (page.protocol !== "https:" || base.origin !== page.origin || base.username || base.password ||
      base.pathname !== "/" || base.search || base.hash || target.origin !== page.origin ||
      target.protocol !== "https:" || target.username || target.password || target.hash || path.includes("\\")) {
    throw new Error("Hosted access requires HTTPS and a same-origin API.");
  }
  return target.href;
}

export function notifySessionExpired(expectedOwner?: string | null) {
  // Async failures belong to the account captured when the request started.
  // An old tab/request must not expire a newly verified account's UI.
  if (expectedOwner !== undefined && expectedOwner !== verifiedOwner) return;
  if (hostedAuthEnabled() && typeof window !== "undefined") window.dispatchEvent(new Event(AUTH_EXPIRED_EVENT));
}

// Only actual visible user input renews a session. Network traffic never calls this gate.
export function createActivityGate(send: () => void, now: () => number = Date.now) {
  let last = -Infinity;
  return {
    suppress() { last = now(); },
    input(event: Pick<Event, "type" | "isTrusted">, visible: boolean) {
      if (!visible || !event.isTrusted || !["keydown", "pointerdown", "wheel", "touchstart"].includes(event.type) || now() - last < ACTIVITY_INTERVAL_MS) return;
      last = now();
      send();
    },
  };
}
