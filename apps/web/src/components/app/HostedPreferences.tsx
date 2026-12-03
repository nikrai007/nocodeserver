"use client";

import { useEffect, useState, type ReactNode } from "react";
import { apiRequest, ApiError } from "@/src/lib/api/client";
import { parseAppearance, parseShellPrefs, SHELL_DEFAULTS } from "@/src/lib/appearance";
import { APP_IDS } from "@/src/data/apps";
import { activatePreferenceOwner, hydrateAppearance, preferenceStorage, PREFERENCE_CHANGE } from "@/src/lib/preference-storage";
import { notifySessionExpired } from "@/src/lib/hosted-auth";
import { parseHostedHiddenApps } from "@/src/lib/hidden-apps";

type Preferences = {
  theme: "light" | "dark";
  appearance: string;
  shell: typeof SHELL_DEFAULTS;
  dock: { hideMode: "always" | "auto"; order: string[] };
  wallpaper: { dark: string; light: string };
  hiddenApps: string[];
};
type Document = { revision: string; preferences: Preferences };

function apply(document: Document) {
  const prefs = document.preferences;
  const hiddenApps = parseHostedHiddenApps(prefs.hiddenApps);
  hydrateAppearance({
    "nocodeserver-theme": prefs.theme,
    "nocodeserver-appearance": prefs.appearance,
    "nocodeserver-shell": JSON.stringify(prefs.shell),
    "nocodeserver-dock-autohide": prefs.dock.hideMode,
    "nocodeserver-dock-order": JSON.stringify(prefs.dock.order),
    "nocodeserver-wallpaper": prefs.wallpaper.dark,
    "nocodeserver-wallpaper-light": prefs.wallpaper.light,
    "nocodeserver-hidden-apps": JSON.stringify(hiddenApps),
  });
  window.document.documentElement.dataset.theme = prefs.theme;
  window.document.documentElement.style.colorScheme = prefs.theme;
  for (const event of ["nocodeserver-theme", "nocodeserver-appearance", "nocodeserver-dock-prefs", "nocodeserver-wallpaper", "nocodeserver-hidden-apps"]) window.dispatchEvent(new Event(event));
}

function snapshot(): Preferences {
  const read = preferenceStorage.getItem;
  return {
    theme: read("nocodeserver-theme") === "light" ? "light" : "dark",
    appearance: parseAppearance(read("nocodeserver-appearance")),
    shell: parseShellPrefs(read("nocodeserver-shell") || ""),
    dock: { hideMode: read("nocodeserver-dock-autohide") === "auto" ? "auto" : "always", order: JSON.parse(read("nocodeserver-dock-order") || JSON.stringify(APP_IDS)) },
    wallpaper: { dark: read("nocodeserver-wallpaper") || "wallpaper-1", light: read("nocodeserver-wallpaper-light") || "wallpaper-1" },
    hiddenApps: parseHostedHiddenApps(JSON.parse(read("nocodeserver-hidden-apps") || "[]")),
  };
}

function neutralAppearance() {
  const root = document.documentElement;
  root.dataset.theme = "dark";
  root.style.colorScheme = "dark";
  for (const key of ["appearance", "compact", "motion", "surface", "glassTone", "materialDock"]) delete root.dataset[key];
  for (const key of ["--glass-intensity", "--glass-saturation", "--glass-tint", "--glass-edge", "--shell-accent", "--shell-blur", "--shell-opacity", "--shell-radius"]) root.style.removeProperty(key);
}

export function HostedPreferences({ ownerId, children }: { ownerId: string; children: ReactNode }) {
  const [ready, setReady] = useState(false);
  const [message, setMessage] = useState("");
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    activatePreferenceOwner(ownerId);
    neutralAppearance();
    let revision = "";
    let timer: ReturnType<typeof setTimeout> | undefined;
    let saving = false;
    let dirty = false;
    let loaded = false;
    const headers = { "X-NCS-Expected-User": ownerId };
    async function load() {
      let document: Document;
      try { document = await apiRequest<Document>("/api/preferences", { headers, signal: controller.signal }); }
      catch (error) { if (!controller.signal.aborted && error instanceof ApiError && error.status === 403) notifySessionExpired(ownerId); throw error; }
      if (controller.signal.aborted) return;
      revision = document.revision;
      apply(document);
      loaded = true;
      setReady(true);
    }
    async function save() {
      if (saving || !dirty || !loaded || controller.signal.aborted) return;
      saving = true; dirty = false;
      try {
        const document = await apiRequest<Document>("/api/preferences", { method: "PUT", headers, body: JSON.stringify({ revision, preferences: snapshot() }), signal: controller.signal });
        if (controller.signal.aborted) return;
        revision = document.revision;
        setMessage("");
      } catch (error) {
        if (controller.signal.aborted) return;
        dirty = false;
        if (error instanceof ApiError && error.status === 403) { notifySessionExpired(ownerId); return; }
        if (error instanceof ApiError && error.status === 409) {
          // A stale tab never overwrites another tab's preferences automatically.
          try { await load(); if (!controller.signal.aborted) setMessage("Preferences changed elsewhere. The latest saved settings were restored."); }
          catch { if (!controller.signal.aborted) setMessage("Preferences could not be refreshed. Reopen this workspace to retry."); }
        } else setMessage("Your latest preferences could not be saved. Change a setting to retry.");
      } finally {
        saving = false;
        if (dirty && !controller.signal.aborted) timer = setTimeout(() => void save(), 400);
      }
    }
    const changed = () => {
      dirty = true;
      clearTimeout(timer);
      timer = setTimeout(() => void save(), 400);
    };
    window.addEventListener(PREFERENCE_CHANGE, changed);
    void load().catch(() => { if (!controller.signal.aborted) setMessage("Preferences are unavailable. Retry to open your workspace."); });
    return () => {
      controller.abort(); clearTimeout(timer);
      window.removeEventListener(PREFERENCE_CHANGE, changed);
      activatePreferenceOwner(null);
      neutralAppearance();
    };
  }, [ownerId, attempt]);
  if (!ready) return <main className="flex min-h-dvh flex-col items-center justify-center gap-3 p-6"><p role="status">{message || "Loading your preferences…"}</p>{message && <button type="button" className="rounded-md border px-3 py-2" onClick={() => { setMessage(""); setAttempt(value => value + 1); }}>Retry</button>}</main>;
  return <>{message && <div role="status" className="fixed inset-x-0 top-0 z-[10000] bg-background p-3 text-center text-sm text-foreground">{message}</div>}{children}</>;
}
