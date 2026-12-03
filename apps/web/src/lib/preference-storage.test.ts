import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { activatePreferenceOwner, hydrateAppearance, preferenceStorage, onPreferenceOwnerReset } from "./preference-storage";
import { clearInjectedDesktopConfig, setInjectedDesktopConfig } from "./runtime/config";

beforeEach(() => { localStorage.clear(); vi.stubEnv("NEXT_PUBLIC_NCS_AUTH_MODE", "oidc"); activatePreferenceOwner(null); });
afterEach(() => { activatePreferenceOwner(null); clearInjectedDesktopConfig(); vi.unstubAllEnvs(); });

it("never imports legacy preferences and isolates ancillary data between verified accounts", () => {
  localStorage.setItem("nocodeserver-files-favorites", "legacy-private-path");
  expect(preferenceStorage.getItem("nocodeserver-files-favorites")).toBeNull();
  preferenceStorage.setItem("nocodeserver-files-favorites", "signed-out-write");
  activatePreferenceOwner("alice");
  expect(preferenceStorage.getItem("nocodeserver-files-favorites")).toBeNull();
  preferenceStorage.setItem("nocodeserver-files-favorites", "alice-private-path");
  activatePreferenceOwner("bob");
  expect(preferenceStorage.getItem("nocodeserver-files-favorites")).toBeNull();
  preferenceStorage.setItem("nocodeserver-files-favorites", "bob-private-path");
  activatePreferenceOwner("alice");
  expect(preferenceStorage.getItem("nocodeserver-files-favorites")).toBe("alice-private-path");
  expect(localStorage.getItem("nocodeserver-files-favorites")).toBe("legacy-private-path");
});

it("resets module caches and keeps hosted appearance only in the active owner's memory", () => {
  const reset = vi.fn(); onPreferenceOwnerReset(reset);
  activatePreferenceOwner("alice");
  hydrateAppearance({ "nocodeserver-theme": "light" });
  expect(preferenceStorage.getItem("nocodeserver-theme")).toBe("light");
  preferenceStorage.setItem("nocodeserver-theme", "dark");
  expect(localStorage.length).toBe(0);
  activatePreferenceOwner("bob");
  expect(preferenceStorage.getItem("nocodeserver-theme")).toBeNull();
  expect(reset).toHaveBeenCalledTimes(2);
});

it("preserves the legacy desktop storage keys", () => {
  setInjectedDesktopConfig({ mode: "desktop", apiOrigin: "http://127.0.0.1:43127", localAuthToken: "test-only", status: "ready" });
  preferenceStorage.setItem("nocodeserver-theme", "light");
  expect(localStorage.getItem("nocodeserver-theme")).toBe("light");
  expect(preferenceStorage.getItem("nocodeserver-theme")).toBe("light");
});
