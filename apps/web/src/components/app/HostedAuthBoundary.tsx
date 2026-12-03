"use client";

import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { BrandMark } from "@/src/components/brand/BrandMark";
import { apiRequest, ApiError } from "@/src/lib/api/client";
import { AUTH_EXPIRED_EVENT, createActivityGate, hostedAuthEnabled, setVerifiedOwner } from "@/src/lib/hosted-auth";
import { HostedPreferences } from "./HostedPreferences";
import { clearHostedCaches } from "@/src/lib/hosted-pwa";

type Phase = "checking" | "ready" | "hidden" | "signed-out" | "unavailable" | "logout-failed" | "offline";
type Session = { userId: string; absoluteExpiresAt: number };
const AccountContext = createContext<(() => Promise<void>) | null>(null);
const buttonClass = "rounded-md border px-3 py-2 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-current disabled:opacity-60";

export function HostedAuthBoundary({ children }: { children: ReactNode }) {
  return hostedAuthEnabled() ? <HostedSession>{children}</HostedSession> : <>{children}</>;
}

export function HostedAccountControls() {
  const signOut = useContext(AccountContext);
  if (!signOut) return null;
  return <section className="ncs-card mt-6 max-w-2xl space-y-3 rounded-[14px] p-4" aria-label="Account">
    <h4 className="font-medium ncs-title">Account</h4>
    <p className="text-sm ncs-muted">Sign out of this workspace on every tab using this session.</p>
    <button type="button" className={buttonClass} onClick={() => void signOut()}>Sign out</button>
  </section>;
}

function HostedSession({ children }: { children: ReactNode }) {
  const [phase, setPhase] = useState<Phase>("checking");
  const [userId, setUserId] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const phaseRef = useRef<Phase>("checking");
  const userRef = useRef<string | null>(null);
  const logoutOwner = useRef<string | null>(null);
  const generation = useRef(0);
  const validation = useRef<AbortController | null>(null);
  const channel = useRef<BroadcastChannel | null>(null);
  const announced = useRef(false);
  const mounted = useRef(false);
  const privateRoot = useRef<HTMLDivElement | null>(null);
  const changePhase = useCallback((next: Phase) => { phaseRef.current = next; setPhase(next); }, []);
  const conceal = useCallback(() => {
    generation.current++;
    validation.current?.abort();
  }, []);
  const expire = useCallback((broadcast = true, owner = userRef.current) => {
    void clearHostedCaches().catch(() => {});
    setVerifiedOwner(null);
    conceal();
    userRef.current = null;
    logoutOwner.current = null;
    setUserId(null);
    setSubmitting(false);
    changePhase("signed-out");
    if (broadcast && owner) channel.current?.postMessage({ type: "signed-out", ownerId: owner });
  }, [conceal, changePhase]);

  const offline = useCallback(() => {
    conceal();
    setVerifiedOwner(null);
    userRef.current = null;
    setUserId(null);
    changePhase("offline");
  }, [conceal, changePhase]);

  const checkSession = useCallback(async (hide = true) => {
    if (navigator.onLine === false) { offline(); return; }
    conceal();
    const attempt = generation.current;
    const abort = new AbortController();
    validation.current = abort;
    if (hide) changePhase("checking");
    try {
      const session = await apiRequest<Session>("/api/auth/session", { signal: abort.signal });
      if (!mounted.current || attempt !== generation.current) return;
      if (!session || typeof session.userId !== "string" || !session.userId || !Number.isFinite(session.absoluteExpiresAt)) throw new Error("Invalid session response");
      const changed = userRef.current !== session.userId;
      if (changed) void clearHostedCaches().catch(() => {});
      setVerifiedOwner(session.userId);
      userRef.current = session.userId;
      logoutOwner.current = null;
      setUserId(session.userId);
      changePhase(document.visibilityState === "visible" ? "ready" : "hidden");
      if (changed || !announced.current) {
        announced.current = true;
        channel.current?.postMessage({ type: "session-changed" });
      }
    } catch (error) {
      if (!mounted.current || attempt !== generation.current || abort.signal.aborted) return;
      if (error instanceof ApiError && error.status === 401) expire();
      else changePhase("unavailable");
    }
  }, [conceal, changePhase, expire, offline]);

  const signOut = useCallback(async () => {
    const owner = userRef.current ?? logoutOwner.current;
    logoutOwner.current = owner;
    conceal();
    const attempt = generation.current;
    userRef.current = null;
    setVerifiedOwner(null);
    setUserId(null);
    changePhase("checking");
    try {
      await apiRequest("/api/auth/logout", { method: "POST", headers: owner ? { "X-NCS-Expected-User": owner } : undefined });
      if (mounted.current && attempt === generation.current) expire(true, owner);
    } catch (error) {
      if (!mounted.current || attempt !== generation.current) return;
      if (error instanceof ApiError && error.status === 401) expire(true, owner);
      else changePhase("logout-failed");
    }
  }, [conceal, changePhase, expire]);

  useEffect(() => {
    mounted.current = true;
    const gate = createActivityGate(() => {
      const attempt = generation.current;
      const owner = userRef.current;
      if (!owner) return;
      void apiRequest("/api/auth/activity", { method: "POST" }).then(() => {
        if (mounted.current && attempt === generation.current && owner === userRef.current) channel.current?.postMessage({ type: "activity", ownerId: owner });
      }).catch((error: unknown) => {
        if (!mounted.current || attempt !== generation.current) return;
        if (!(error instanceof ApiError && error.status === 401)) changePhase("unavailable");
      });
    });
    if (typeof BroadcastChannel !== "undefined") {
      channel.current = new BroadcastChannel("ncs-hosted-session");
      channel.current.onmessage = (event: MessageEvent) => {
        if (event.data?.type === "signed-out" && userRef.current && event.data.ownerId === userRef.current) expire(false);
        else if (event.data?.type === "session-changed") void checkSession();
        else if (event.data?.type === "activity" && userRef.current && event.data.ownerId === userRef.current) gate.suppress();
      };
    }
    const onExpired = () => expire();
    const onInput = (event: Event) => {
      if (phaseRef.current === "ready") gate.input(event, document.visibilityState === "visible");
    };
    const onVisibility = () => {
      if (document.visibilityState === "hidden") { conceal(); changePhase("hidden"); }
      else void checkSession();
    };
    const onResume = () => { void checkSession(); };
    const onPageHide = () => {
      // pagehide may freeze React before its commit; conceal the BFCache snapshot now.
      if (privateRoot.current) { privateRoot.current.hidden = true; privateRoot.current.inert = true; }
      conceal(); changePhase("hidden");
    };
    window.addEventListener("offline", offline);
    window.addEventListener("online", onResume);
    window.addEventListener("pageshow", onResume);
    window.addEventListener("pagehide", onPageHide);
    window.addEventListener(AUTH_EXPIRED_EVENT, onExpired);
    document.addEventListener("visibilitychange", onVisibility);
    const inputs = ["keydown", "pointerdown", "wheel", "touchstart"];
    inputs.forEach(type => document.addEventListener(type, onInput, { capture: true, passive: true }));
    // Read-only checks detect idle expiry even while every application is quiet.
    const timer = window.setInterval(() => {
      if (phaseRef.current === "ready" && document.visibilityState === "visible") void checkSession(false);
    }, 30_000);
    void checkSession();
    return () => {
      mounted.current = false;
      setVerifiedOwner(null);
      conceal();
      window.clearInterval(timer);
      window.removeEventListener(AUTH_EXPIRED_EVENT, onExpired);
      window.removeEventListener("offline", offline);
      window.removeEventListener("online", onResume);
      window.removeEventListener("pageshow", onResume);
      window.removeEventListener("pagehide", onPageHide);
      document.removeEventListener("visibilitychange", onVisibility);
      inputs.forEach(type => document.removeEventListener(type, onInput, true));
      channel.current?.close();
      channel.current = null;
    };
  }, [checkSession, changePhase, conceal, expire, offline]);

  const ready = phase === "ready";
  return <AccountContext.Provider value={signOut}>
    {userId && <div ref={privateRoot} key={userId} hidden={!ready} inert={!ready} className="h-full"><HostedPreferences ownerId={userId}>{children}</HostedPreferences></div>}
    {!ready && <main className="flex min-h-dvh flex-col items-center justify-center gap-4 bg-background px-6 text-center text-foreground">
      <BrandMark size={48} />
      {phase === "offline" ? <>
        <h1 className="text-xl font-semibold">Connection required</h1>
        <p role="status" className="max-w-sm text-sm opacity-80">Your workspace is unavailable offline. Reconnect so we can verify your session.</p>
        <button type="button" className={buttonClass} onClick={() => void checkSession()}>Retry connection</button>
      </> : phase === "signed-out" ? <>
        <h1 className="text-xl font-semibold">Sign in to NoCode Server</h1>
        <p className="max-w-sm text-sm opacity-80">Continue with a fresh email code to open your workspace.</p>
        <form method="post" action="/api/auth/login" onSubmit={() => setSubmitting(true)}>
          <button className={buttonClass} type="submit" disabled={submitting}>{submitting ? "Opening sign-in…" : "Sign in with email"}</button>
        </form>
      </> : phase === "unavailable" || phase === "logout-failed" ? <>
        <h1 className="text-xl font-semibold">{phase === "logout-failed" ? "Sign-out could not be confirmed" : "Session check unavailable"}</h1>
        <p role="alert" className="max-w-sm text-sm opacity-80">{phase === "logout-failed" ? "Your session may still be active. Retry signing out or check your session." : "Your workspace is hidden until we can verify your session. Check your connection and retry."}</p>
        <div className="flex flex-wrap justify-center gap-3">
          {phase === "logout-failed" && <button type="button" className={buttonClass} onClick={() => void signOut()}>Retry sign out</button>}
          <button type="button" className={buttonClass} onClick={() => void checkSession()}>Check session</button>
        </div>
      </> : <p role="status" className="text-sm opacity-80">{phase === "hidden" ? "Workspace hidden while this tab is inactive." : "Checking your session…"}</p>}
    </main>}
  </AccountContext.Provider>;
}
