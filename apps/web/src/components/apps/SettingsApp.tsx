"use client";

import styles from "./settings-layout.module.css";
import { AISettings } from "@/src/components/ai/AISettings";
import { HostedAccountControls } from "@/src/components/app/HostedAuthBoundary";
import { HostedAdminPanel } from "@/src/components/settings/HostedAdminPanel";
import { HostedSupportPanel } from "@/src/components/settings/HostedSupportPanel";
import { hostedAuthEnabled } from "@/src/lib/hosted-auth";
import { useRef, useState } from "react";

import { AppearanceSettings } from "@/src/components/shell/AppearanceSettings";
import { useAppearance } from "@/src/lib/appearance";
import { useWallpaper, type WallpaperId } from "@/src/lib/wallpaper";

/**
 * Settings: General tab with wallpaper selection.
 * Never displays tokens, encryption keys, passwords, or private keys.
 */
export function SettingsApp({ initialSection = "general" }: { initialSection?: "general" | "ai" }) {
  const [section, setSection] = useState(initialSection);
  const {
    wallpaperId,
    wallpaperSrc,
    wallpapers,
    customSrc,
    hasCustom,
    setWallpaper,
    setCustomWallpaper,
    clearCustomWallpaper,
  } = useWallpaper();
  const [wallpaperError, setWallpaperError] = useState<string | null>(null);
  const wallpaperInputRef = useRef<HTMLInputElement>(null);
  const { appearance, setAppearance, prefs, updatePrefs } = useAppearance();

  const appearanceSettingsEnabled = appearance === "aura" || appearance === "material-web";

  return (
    <div className={`${styles.frame} ncs-app`}>
      <div className={styles.layout}>
        <aside className={`${styles.navigation} ncs-sidebar`}>
          <p className="mb-2 px-2 text-[10px] font-semibold uppercase tracking-[0.16em] ncs-muted">
            Settings
          </p>
          <button
            type="button"
            aria-current={section === "general" ? "page" : undefined}
            onClick={() => setSection("general")}
            className={`${section === "general" ? "ncs-selected" : ""} rounded-md px-2 py-1.5 text-left`}
          >
            General
          </button>
          <button
            type="button"
            aria-current={section === "ai" ? "page" : undefined}
            onClick={() => setSection("ai")}
            className={`${section === "ai" ? "ncs-selected" : ""} rounded-md px-2 py-1.5 text-left`}
          >
            AI
          </button>
        </aside>
        {section === "ai" ? (
          <div className="min-w-0 flex-1 overflow-auto">
            <AISettings />
          </div>
        ) : (
          <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-auto px-6 py-8">
            <h3 className="text-2xl font-semibold tracking-tight ncs-title">General</h3>
            <HostedAccountControls />
            <HostedAdminPanel />
            <HostedSupportPanel />
            <section
              className="ncs-card mt-6 max-w-2xl space-y-3 rounded-[14px] p-4"
              aria-label="Theme"
            >
              <h4 className="text-sm font-medium ncs-title">Theme</h4>
              <p className="text-sm leading-6 ncs-muted">
                NCS OS is this desktop — the NoCode Server look, with the dock, windows and menus
                you are using now. Aura swaps in a side rail, Material Web opens a Material 3
                workspace. Light and Dark apply to all three.
              </p>
              <div className="flex flex-wrap items-center gap-4">
                <div className="flex flex-wrap gap-2" role="radiogroup" aria-label="Theme">
                  <ThemeChoice
                    id="ncsos"
                    label="NCS OS"
                    selected={appearance === "ncsos"}
                    onSelect={() => setAppearance("ncsos")}
                  />
                  <ThemeChoice
                    id="aura"
                    label="Aura"
                    selected={appearance === "aura"}
                    onSelect={() => setAppearance("aura")}
                  />
                  <ThemeChoice
                    id="material-web"
                    label="Material Web"
                    selected={appearance === "material-web"}
                    onSelect={() => setAppearance("material-web")}
                  />
                </div>
                <div
                  className="flex items-center gap-2"
                  role="radiogroup"
                  aria-label="Surface mode"
                >
                  <span className="text-xs ncs-muted">Surface</span>
                  <ThemeChoice
                    id="solid"
                    label="Current"
                    selected={prefs.surfaceMode === "solid"}
                    onSelect={() => updatePrefs({ surfaceMode: "solid" })}
                  />
                  <ThemeChoice
                    id="glass"
                    label="Glass"
                    selected={prefs.surfaceMode === "glass"}
                    onSelect={() => updatePrefs({ surfaceMode: "glass" })}
                  />
                </div>
              </div>
              <AppearanceSettings showSurface={false} showGeneral={appearanceSettingsEnabled} />
            </section>
            <section
              className="ncs-card mt-6 max-w-2xl space-y-3 rounded-[14px] p-4"
              aria-labelledby="settings-wallpaper"
            >
              <h4 id="settings-wallpaper" className="text-sm font-medium ncs-title">
                Wallpaper
              </h4>
              <p className="text-sm leading-6 ncs-muted">
                {hostedAuthEnabled() ? "Choose a built-in scene. Your selection is saved to your account. Custom uploads are not yet available for hosted accounts." : "Choose one of the built-in scenes, or upload your own image. The selection is saved in this browser."}
              </p>
              <div
                className="grid grid-cols-2 gap-3 sm:grid-cols-3"
                role="listbox"
                aria-label="Wallpaper"
              >
                {wallpapers.map((option) => (
                  <WallpaperChoice
                    key={option.id}
                    id={option.id}
                    name={option.name}
                    src={option.src}
                    selected={wallpaperId === option.id}
                    onSelect={() => {
                      setWallpaperError(null);
                      setWallpaper(option.id);
                    }}
                  />
                ))}
                {hasCustom ? (
                  <WallpaperChoice
                    id="custom"
                    name="Custom"
                    src={customSrc || wallpaperSrc}
                    selected={wallpaperId === "custom"}
                    onSelect={() => {
                      setWallpaperError(null);
                      setWallpaper("custom");
                    }}
                  />
                ) : !hostedAuthEnabled() ? (
                  <button
                    type="button"
                    role="option"
                    aria-selected={false}
                    aria-label="Upload wallpaper"
                    onClick={() => wallpaperInputRef.current?.click()}
                    className="flex aspect-16/10 flex-col items-center justify-center gap-1.5 rounded-xl border border-dashed border-white/20 text-[12px] ncs-muted outline-none transition hover:border-white/40 hover:bg-white/6"
                  >
                    <span className="text-[18px] leading-none text-white/55">+</span>
                    Upload
                  </button>
                ) : null}
              </div>
              {!hostedAuthEnabled() && <div className="flex flex-wrap gap-2">
                <input
                  ref={wallpaperInputRef}
                  type="file"
                  accept="image/*"
                  className="sr-only"
                  tabIndex={-1}
                  aria-hidden
                  onChange={(event) => {
                    const file = event.target.files?.[0];
                    event.target.value = "";
                    if (!file) return;
                    setWallpaperError(null);
                    void setCustomWallpaper(file).catch((err) => {
                      setWallpaperError(
                        err instanceof Error ? err.message : "Unable to use that image.",
                      );
                    });
                  }}
                />
                <button
                  type="button"
                  className="rounded-md border border-white/15 bg-white/5 px-3 py-1.5 text-sm ncs-title hover:bg-white/10"
                  onClick={() => wallpaperInputRef.current?.click()}
                >
                  Upload wallpaper…
                </button>
                {hasCustom ? (
                  <button
                    type="button"
                    className="rounded-md border border-white/15 bg-white/5 px-3 py-1.5 text-sm ncs-title hover:bg-white/10"
                    onClick={() => {
                      setWallpaperError(null);
                      void clearCustomWallpaper().catch((err) => {
                        setWallpaperError(
                          err instanceof Error ? err.message : "Unable to remove custom wallpaper.",
                        );
                      });
                    }}
                  >
                    Remove custom
                  </button>
                ) : null}
              </div>}
              {wallpaperError ? (
                <p className="text-sm text-red-300/90" role="alert">
                  {wallpaperError}
                </p>
              ) : null}
            </section>
          </div>
        )}
      </div>
    </div>
  );
}

function ThemeChoice({
  label,
  selected,
  onSelect,
}: {
  id: string;
  label: string;
  selected: boolean;
  onSelect: () => void;
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onSelect}
      className={`rounded-full px-4 py-1.5 text-sm outline-none ${
        selected ? "bg-[var(--toggle-active)] text-[var(--toggle-active-fg)]" : "ncs-card ncs-title"
      }`}
    >
      {label}
    </button>
  );
}

function WallpaperChoice({
  name,
  src,
  selected,
  onSelect,
}: {
  id: WallpaperId;
  name: string;
  src: string;
  selected: boolean;
  onSelect: () => void;
}) {
  return (
    <button
      type="button"
      role="option"
      aria-selected={selected}
      aria-label={name}
      onClick={onSelect}
      className={`overflow-hidden rounded-xl border text-left outline-none transition ${
        selected ? "border-sky-400 ring-2 ring-sky-400/50" : "border-white/15 hover:border-white/35"
      }`}
    >
      <span
        className="block aspect-16/10 bg-cover bg-center"
        style={src ? { backgroundImage: `url("${src}")` } : undefined}
      />
      <span className="block px-2.5 py-2 text-[12px] ncs-title">{name}</span>
    </button>
  );
}
