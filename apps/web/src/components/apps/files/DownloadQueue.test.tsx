// @vitest-environment-options {"url":"https://ncs.example"}
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useDownloadQueue } from "./DownloadQueue";
import { AUTH_EXPIRED_EVENT, setVerifiedOwner } from "@/src/lib/hosted-auth";
import type { FileEntry } from "@/src/lib/api/files";

afterEach(() => { setVerifiedOwner(null); vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

it("does not expire a new account when an old progress download returns 401", async () => {
  vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc");
  vi.stubEnv("NEXT_PUBLIC_API_BASE", "");
  let finish!: (response: Response) => void;
  const fetcher = vi.fn<typeof fetch>().mockImplementation(() => new Promise<Response>(resolve => { finish = resolve; }));
  vi.stubGlobal("fetch", fetcher);
  const expired = vi.fn(); window.addEventListener(AUTH_EXPIRED_EVENT, expired);
  try {
    setVerifiedOwner("alice");
    const { result, unmount } = renderHook(() => useDownloadQueue("server-a"));
    const file: FileEntry = { path: "/file", name: "file", size: 1, type: "file", mode: "", modified: "" };
    act(() => result.current.start([file]));
    expect(new Headers(fetcher.mock.calls[0]?.[1]?.headers).get("X-NCS-Expected-User")).toBe("alice");
    setVerifiedOwner("bob");
    await act(async () => finish(new Response("{}", { status: 401 })));
    await waitFor(() => expect(result.current.items[0].state).toBe("failed"));
    expect(expired).not.toHaveBeenCalled();
    unmount();
  } finally { window.removeEventListener(AUTH_EXPIRED_EVENT, expired); }
});
