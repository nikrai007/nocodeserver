// @vitest-environment-options {"url":"https://ncs.example"}
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { aiFetch } from "./ai";
import { AUTH_EXPIRED_EVENT, setVerifiedOwner } from "./hosted-auth";
import { useDownloadQueue } from "@/src/components/apps/files/DownloadQueue";
import type { FileEntry } from "./api/files";

beforeEach(() => { vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc"); vi.stubEnv("NEXT_PUBLIC_API_BASE", ""); setVerifiedOwner("alice"); });
afterEach(() => { setVerifiedOwner(null); vi.unstubAllEnvs(); vi.unstubAllGlobals(); });

it("reports streaming AI authentication failure and refuses foreign API origins", async () => {
  const expired = vi.fn();
  window.addEventListener(AUTH_EXPIRED_EVENT, expired);
  const fetcher = vi.fn().mockResolvedValue(new Response("{}", { status: 401 }));
  vi.stubGlobal("fetch", fetcher);
  try {
    await expect(aiFetch("chat")).rejects.toThrow("Sign in again");
    expect(expired).toHaveBeenCalledTimes(1);
    expect(new Headers(fetcher.mock.lastCall?.[1].headers).get("X-NCS-Expected-User")).toBe("alice");
    expect(fetcher).toHaveBeenCalledWith("https://ncs.example/api/ai/chat", expect.objectContaining({ credentials: "same-origin", redirect: "error" }));
    vi.stubEnv("NEXT_PUBLIC_API_BASE", "https://foreign.example");
    await expect(aiFetch("chat")).rejects.toThrow();
    expect(fetcher).toHaveBeenCalledTimes(1);
  } finally { window.removeEventListener(AUTH_EXPIRED_EVENT, expired); }
});

const file = { path: "/private.txt", name: "private.txt", size: 12 } as FileEntry;

it("aborts an active download when its private workspace unmounts", () => {
  const fetcher = vi.fn().mockReturnValue(new Promise(() => {}));
  vi.stubGlobal("fetch", fetcher);
  const { result, unmount } = renderHook(() => useDownloadQueue("server-a"));
  act(() => result.current.start([file]));
  const signal = fetcher.mock.calls[0][1].signal as AbortSignal;
  expect(new Headers(fetcher.mock.calls[0][1].headers).get("X-NCS-Expected-User")).toBe("alice");
  expect(signal.aborted).toBe(false);
  unmount();
  expect(signal.aborted).toBe(true);
});

it("reports download authentication failure to the session boundary", async () => {
  const expired = vi.fn();
  window.addEventListener(AUTH_EXPIRED_EVENT, expired);
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("{}", { status: 401 })));
  try {
    const { result } = renderHook(() => useDownloadQueue("server-a"));
    act(() => result.current.start([file]));
    await waitFor(() => expect(result.current.items[0].state).toBe("failed"));
    expect(expired).toHaveBeenCalledTimes(1);
  } finally { window.removeEventListener(AUTH_EXPIRED_EVENT, expired); }
});
