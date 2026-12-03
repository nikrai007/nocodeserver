import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { HostedPreferences } from "./HostedPreferences";
import { apiRequest, ApiError } from "@/src/lib/api/client";
import { SHELL_DEFAULTS } from "@/src/lib/appearance";
import { APP_IDS } from "@/src/data/apps";
import { preferenceStorage } from "@/src/lib/preference-storage";
import { WallpaperProvider, useWallpaper } from "@/src/lib/wallpaper";
import { useHiddenApps, parseHostedHiddenApps } from "@/src/lib/hidden-apps";

vi.mock("@/src/lib/api/client", async importOriginal => ({ ...await importOriginal<typeof import("@/src/lib/api/client")>(), apiRequest: vi.fn() }));
const request = vi.mocked(apiRequest);
const document = { revision: "rev-a", preferences: { theme: "light", appearance: "aura", shell: SHELL_DEFAULTS, dock: { hideMode: "always", order: [...APP_IDS] }, wallpaper: { dark: "wallpaper-2", light: "wallpaper-3" }, hiddenApps: [] as string[] } };
beforeEach(() => { request.mockReset(); vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc"); });
afterEach(() => { vi.useRealTimers(); vi.unstubAllEnvs(); vi.unstubAllGlobals(); });

it("loads server preferences before private children and clears identity state on unmount", async () => {
  request.mockResolvedValue(document);
  const { unmount } = render(<HostedPreferences ownerId="alice"><p>Workspace</p></HostedPreferences>);
  expect(screen.queryByText("Workspace")).not.toBeInTheDocument();
  await screen.findByText("Workspace");
  expect(preferenceStorage.getItem("nocodeserver-theme")).toBe("light");
  expect(window.document.documentElement.dataset.theme).toBe("light");
  unmount();
  expect(preferenceStorage.getItem("nocodeserver-theme")).toBeNull();
  expect(window.document.documentElement.dataset.theme).toBe("dark");
});

it("ignores late preference responses after account unmount", async () => {
  let resolve!: (value: typeof document) => void;
  request.mockImplementationOnce(() => new Promise(done => { resolve = done; }));
  const { unmount } = render(<HostedPreferences ownerId="alice"><p>Workspace</p></HostedPreferences>);
  const signal = request.mock.calls[0][1]?.signal;
  unmount();
  await act(async () => resolve(document));
  expect(signal?.aborted).toBe(true);
  expect(preferenceStorage.getItem("nocodeserver-theme")).toBeNull();
});

it("uses conditional revisions and reloads rather than overwriting a conflicting tab", async () => {
  request.mockResolvedValueOnce(document).mockRejectedValueOnce(new ApiError("stale", 409)).mockResolvedValueOnce({ ...document, revision: "rev-b" });
  render(<HostedPreferences ownerId="alice"><p>Workspace</p></HostedPreferences>);
  await screen.findByText("Workspace");
  vi.useFakeTimers();
  act(() => preferenceStorage.setItem("nocodeserver-theme", "dark"));
  await act(async () => { await vi.advanceTimersByTimeAsync(400); });
  expect(JSON.parse(request.mock.calls[1][1]?.body as string).revision).toBe("rev-a");
  expect(request.mock.calls[1][1]?.method).toBe("PUT");
  expect(new Headers(request.mock.calls[1][1]?.headers).get("X-NCS-Expected-User")).toBe("alice");
  expect(request.mock.calls[2][0]).toBe("/api/preferences");
  expect(request).toHaveBeenCalledTimes(3);
  expect(screen.getByText(/Preferences changed elsewhere/)).toBeVisible();
  expect(preferenceStorage.getItem("nocodeserver-theme")).toBe("light");
});

it("never opens the legacy custom-wallpaper database for hosted accounts", async () => {
  request.mockResolvedValue(document);
  const open = vi.fn(); vi.stubGlobal("indexedDB", { open });
  function Wallpaper() { const value = useWallpaper(); return <p>{value.hasCustom ? "Custom" : "Built-in"}</p>; }
  render(<HostedPreferences ownerId="alice"><WallpaperProvider><Wallpaper /></WallpaperProvider></HostedPreferences>);
  await waitFor(() => expect(screen.getByText("Built-in")).toBeVisible());
  expect(open).not.toHaveBeenCalled();
});

function VisibilityControls() {
  const { hidden, hide, showAll } = useHiddenApps("server-a");
  return <><p>{hidden.has("terminal") ? "Terminal hidden" : "Terminal visible"}</p><button onClick={() => hide("terminal")}>Hide terminal</button><button onClick={showAll}>Restore apps</button></>;
}

it("persists hide and restore across account remounts without changing Bob's catalog", async () => {
  const saved = new Map<string, typeof document>();
  request.mockImplementation(async (_path, options) => {
    const owner = new Headers(options?.headers).get("X-NCS-Expected-User")!;
    if (options?.method === "PUT") {
      const next = JSON.parse(options.body as string) as typeof document;
      saved.set(owner, { ...next, revision: "saved" });
    }
    return saved.get(owner) || document;
  });
  vi.useFakeTimers();
  let view!: ReturnType<typeof render>;
  await act(async () => { view = render(<HostedPreferences key="alice" ownerId="alice"><VisibilityControls /></HostedPreferences>); });
  fireEvent.click(screen.getByRole("button", { name: "Hide terminal" }));
  await act(async () => { await vi.advanceTimersByTimeAsync(400); });
  expect(saved.get("alice")?.preferences.hiddenApps).toEqual(["terminal"]);
  view.unmount();
  await act(async () => { view = render(<HostedPreferences key="bob" ownerId="bob"><VisibilityControls /></HostedPreferences>); });
  expect(screen.getByText("Terminal visible")).toBeVisible();
  expect(saved.has("bob")).toBe(false);
  view.unmount();
  await act(async () => { view = render(<HostedPreferences key="alice" ownerId="alice"><VisibilityControls /></HostedPreferences>); });
  expect(screen.getByText("Terminal hidden")).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Restore apps" }));
  await act(async () => { await vi.advanceTimersByTimeAsync(400); });
  expect(saved.get("alice")?.preferences.hiddenApps).toEqual([]);
  view.unmount();
  await act(async () => { render(<HostedPreferences ownerId="alice"><VisibilityControls /></HostedPreferences>); });
  expect(screen.getByText("Terminal visible")).toBeVisible();
});

it("does not show or overwrite an empty catalog preference when its fetch fails", async () => {
  request.mockRejectedValue(new ApiError("unavailable", 503));
  render(<HostedPreferences ownerId="alice"><VisibilityControls /></HostedPreferences>);
  await screen.findByText("Preferences are unavailable. Retry to open your workspace.");
  expect(screen.queryByText("Terminal visible")).not.toBeInTheDocument();
  expect(request).toHaveBeenCalledTimes(1);
  expect(request.mock.calls[0][1]?.method).toBeUndefined();
});

it("rejects unknown or duplicate cloud visibility IDs instead of treating them as empty", () => {
  expect(() => parseHostedHiddenApps(["terminal", "terminal"])).toThrow();
  expect(() => parseHostedHiddenApps(["unknown"])).toThrow();
  expect(() => parseHostedHiddenApps(null)).toThrow();
  expect(parseHostedHiddenApps([])).toEqual([]);
});
