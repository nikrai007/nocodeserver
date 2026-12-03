"use client";

import { preferenceStorage } from "@/src/lib/preference-storage";

import { useEffect, useMemo, useSyncExternalStore } from "react";

export type AppearanceId = "ncsos" | "aura" | "material-web";

const APPEARANCE_KEY = "nocodeserver-appearance";
const PREFS_KEY = "nocodeserver-shell";
const EVENT = "nocodeserver-appearance";

export const ACCENT_PRESETS = {
  Lavender: "#d0bcff",
  Purple: "#e2b0ff",
  Blue: "#a8c7fa",
  Cyan: "#7fd9e0",
  Rose: "#ffb1c8",
} as const;

export const SHELL_DEFAULTS = {
  accent: "#d0bcff",
  blur: 14,
  opacity: 94,
  radius: 18,
  right: false,
  compact: false,
  reduced: false,
  clock12: false,
  surfaceMode: "solid" as SurfaceMode,
  glassTone: "auto" as GlassTone,
  materialDockCollapsed: false,
  glassIntensity: 72,
  glassSaturation: 160,
  glassTint: 14,
  glassEdge: 62,
};

export type SurfaceMode = "solid" | "glass";
export type GlassTone = "auto" | "light" | "black";

export type ShellPrefs = typeof SHELL_DEFAULTS & {
  surfaceMode: SurfaceMode;
  glassTone: GlassTone;
};

function emit() {
  window.dispatchEvent(new Event(EVENT));
}

function subscribe(onStoreChange: () => void) {
  window.addEventListener(EVENT, onStoreChange);
  window.addEventListener("storage", onStoreChange);
  return () => {
    window.removeEventListener(EVENT, onStoreChange);
    window.removeEventListener("storage", onStoreChange);
  };
}

/** Older builds stored the default desktop as "macos"; treat it as NCS OS. */
const LEGACY_APPEARANCE_IDS: Record<string, AppearanceId> = {
  macos: "ncsos",
  matweb: "material-web",
};

export function parseAppearance(raw: string | null): AppearanceId {
  if (!raw) return "ncsos";
  if (raw === "aura" || raw === "material-web") return raw;
  return LEGACY_APPEARANCE_IDS[raw] ?? "ncsos";
}

function readAppearance(): AppearanceId {
  try {
    return parseAppearance(preferenceStorage.getItem(APPEARANCE_KEY));
  } catch {
    return "ncsos";
  }
}

function readPrefsRaw() {
  try {
    return preferenceStorage.getItem(PREFS_KEY) || "";
  } catch {
    return "";
  }
}

export function parseShellPrefs(raw: string): ShellPrefs {
  const next = { ...SHELL_DEFAULTS };
  try {
    const parsed = JSON.parse(raw) as Partial<ShellPrefs>;
    if (typeof parsed.accent === "string" && /^#[\da-f]{6}$/i.test(parsed.accent)) {
      next.accent = parsed.accent;
    }
    for (const key of [
      "right",
      "compact",
      "reduced",
      "clock12",
      "materialDockCollapsed",
    ] as const) {
      if (typeof parsed[key] === "boolean") next[key] = parsed[key];
    }
    if (parsed.surfaceMode === "solid" || parsed.surfaceMode === "glass") {
      next.surfaceMode = parsed.surfaceMode;
    }
    if (
      parsed.glassTone === "auto" ||
      parsed.glassTone === "light" ||
      parsed.glassTone === "black"
    ) {
      next.glassTone = parsed.glassTone;
    }
    const ranges = {
      blur: [0, 30],
      opacity: [60, 100],
      radius: [6, 32],
      glassIntensity: [0, 100],
      glassSaturation: [100, 260],
      glassTint: [0, 60],
      glassEdge: [0, 100],
    } as const;
    for (const key of [
      "blur",
      "opacity",
      "radius",
      "glassIntensity",
      "glassSaturation",
      "glassTint",
      "glassEdge",
    ] as const) {
      const value = parsed[key];
      if (typeof value === "number" && Number.isFinite(value)) {
        const [min, max] = ranges[key];
        next[key] = Math.min(max, Math.max(min, value));
      }
    }
  } catch {
    return SHELL_DEFAULTS;
  }
  return next;
}

export function useAppearance() {
  const appearance = useSyncExternalStore(subscribe, readAppearance, () => "ncsos" as AppearanceId);
  const raw = useSyncExternalStore(subscribe, readPrefsRaw, () => "");
  const prefs = useMemo(() => parseShellPrefs(raw), [raw]);

  function setAppearance(next: AppearanceId) {
    try {
      preferenceStorage.setItem(APPEARANCE_KEY, next);
    } catch {
      // Ignore private-mode storage failures.
    }
    emit();
  }

  function updatePrefs(patch: Partial<ShellPrefs>) {
    try {
      preferenceStorage.setItem(
        PREFS_KEY,
        JSON.stringify({ ...parseShellPrefs(readPrefsRaw()), ...patch }),
      );
    } catch {
      // Ignore private-mode storage failures.
    }
    emit();
  }

  return { appearance, setAppearance, prefs, updatePrefs };
}

/** Applies appearance and global surface-mode tokens. Light/dark stays on the theme toggle. */
export function AppearanceEffects() {
  const { appearance, prefs } = useAppearance();
  useEffect(() => {
    const root = document.documentElement;
    if (appearance !== "aura" && appearance !== "material-web") {
      delete root.dataset.appearance;
    } else {
      root.dataset.appearance = appearance;
    }
    root.dataset.compact = String(prefs.compact);
    root.dataset.motion = prefs.reduced ? "reduced" : "system";
    root.dataset.surface = prefs.surfaceMode;
    root.dataset.glassTone = prefs.glassTone;
    root.dataset.materialDock = prefs.materialDockCollapsed ? "collapsed" : "expanded";
    root.style.setProperty("--glass-intensity", String(prefs.glassIntensity / 100));
    root.style.setProperty("--glass-saturation", String(prefs.glassSaturation / 100));
    root.style.setProperty("--glass-tint", `${prefs.glassTint}%`);
    root.style.setProperty("--glass-edge", String(prefs.glassEdge / 100));
    if (appearance === "aura" || appearance === "material-web") {
      root.style.setProperty("--shell-accent", prefs.accent);
      root.style.setProperty("--shell-blur", `${prefs.blur}px`);
      root.style.setProperty("--shell-opacity", `${prefs.opacity}%`);
      root.style.setProperty("--shell-radius", `${prefs.radius}px`);
    } else {
      for (const name of ["--shell-accent", "--shell-blur", "--shell-opacity", "--shell-radius"]) {
        root.style.removeProperty(name);
      }
    }
  }, [appearance, prefs]);
  return null;
}
