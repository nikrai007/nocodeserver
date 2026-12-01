"use client";

import { ConnectAIButton } from "@/src/components/ai/ConnectAIButton";

import Image from "next/image";
import { useEffect, useRef, useState, type MouseEvent, type ReactNode } from "react";
import {
  Activity,
  Command,
  Database,
  FileText,
  Gauge,
  Globe2,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Server,
  SlidersHorizontal,
  Sun,
  Terminal,
  X,
} from "lucide-react";

import { AppearanceSettings } from "@/src/components/shell/AppearanceSettings";
import { DesktopShortcuts } from "@/src/components/desktop/DesktopShortcuts";
import { WindowManager } from "@/src/components/window/WindowManager";
import { useWindowManager } from "@/src/components/window/window-context";
import { APP_META, visibleDockOrder, type AppId, type DockAppId } from "@/src/data/apps";
import { APP_ICONS } from "@/src/lib/app-icons";
import { useAppearance } from "@/src/lib/appearance";
import { formatDockBadge, useDockActivity } from "@/src/lib/dock-activity";
import { useDockPrefs } from "@/src/lib/dock-prefs";
import { useTheme } from "@/src/lib/theme";
import { WallpaperBackdrop } from "@/src/lib/wallpaper";
import { loadMaterialWeb } from "@/src/material-web/tokens";

type Panel = "launcher" | "settings" | null;

const APP_GROUPS: Array<{ label: string; apps: AppId[] }> = [
  { label: "Workspace", apps: ["servers", "dashboard", "files", "terminal"] },
  { label: "Tools", apps: ["editor", "applications", "domains", "databases"] },
  { label: "System", apps: ["settings", "about"] },
];

function appTitle(id: AppId) {
  return id === "about" ? "Info" : APP_META[id].title;
}

/** Shows the platform's actual command key instead of always assuming a Mac. */
function modifierKey() {
  if (typeof navigator === "undefined") return "Ctrl+";
  return /Mac|iPhone|iPad|iPod/.test(navigator.platform) ? "⌘" : "Ctrl+";
}

export function preserveViewportX(x: number, previousStageLeft: number, nextStageLeft: number) {
  return x + previousStageLeft - nextStageLeft;
}

export function MaterialWebDesktop() {
  const {
    windows,
    focusedId,
    clearFocus,
    closeWindow,
    focusWindow,
    openWindow,
    toggleDockApp,
    updateWindowPosition,
  } = useWindowManager();
  const { theme, toggleTheme } = useTheme();
  const { prefs, updatePrefs } = useAppearance();
  const collapsed = prefs.materialDockCollapsed;
  const { order } = useDockPrefs();
  const activity = useDockActivity();
  const [panel, setPanel] = useState<Panel>(null);
  const [clock, setClock] = useState("");
  const apps: AppId[] = [...visibleDockOrder(order), "about"];
  const activeApp = windows.find((item) => item.id === focusedId)?.app;
  const runningApps = new Set(windows.map((item) => item.app)).size;

  useEffect(() => {
    void loadMaterialWeb();
  }, []);

  useEffect(() => {
    const tick = () =>
      setClock(
        new Date().toLocaleTimeString([], {
          hour: "2-digit",
          minute: "2-digit",
          hour12: prefs.clock12,
        }),
      );
    tick();
    const id = window.setInterval(tick, 15000);
    return () => window.clearInterval(id);
  }, [prefs.clock12]);

  useEffect(() => {
    function isTypingTarget(target: EventTarget | null) {
      if (!(target instanceof HTMLElement)) return false;
      if (target.closest(".xterm") || target.closest(".xterm-helper-textarea")) return true;
      const tag = target.tagName;
      return tag === "INPUT" || tag === "TEXTAREA" || target.isContentEditable;
    }

    function onKey(event: KeyboardEvent) {
      const meta = event.metaKey || event.ctrlKey;
      if (event.key === "Escape") {
        setPanel(null);
        return;
      }
      if (!meta) return;
      if (event.key.toLowerCase() === "k") {
        event.preventDefault();
        setPanel((current) => (current === "launcher" ? null : "launcher"));
      }
      if (event.key.toLowerCase() === ",") {
        event.preventDefault();
        openWindow("settings");
      }
      if (event.key.toLowerCase() === "w") {
        if (isTypingTarget(event.target) || !focusedId) return;
        event.preventDefault();
        closeWindow(focusedId);
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [closeWindow, focusedId, openWindow]);

  function toggle(next: Panel) {
    setPanel((current) => (current === next ? null : next));
  }

  function toggleNavigation() {
    const stageLeft = document.querySelector(".mw-stage")?.getBoundingClientRect().left ?? 0;
    updatePrefs({ materialDockCollapsed: !collapsed });
    // ponytail: two frames cover the persisted preference render; use ResizeObserver if rail width animates.
    requestAnimationFrame(() => {
      requestAnimationFrame(() => {
        const nextLeft =
          document.querySelector(".mw-stage")?.getBoundingClientRect().left ?? stageLeft;
        const delta = stageLeft - nextLeft;
        if (!delta) return;
        windows.forEach((item) =>
          updateWindowPosition(item.id, preserveViewportX(item.x, stageLeft, nextLeft), item.y),
        );
      });
    });
  }

  function onPointerDown(event: MouseEvent<HTMLElement>) {
    if (!(event.target instanceof Element)) return;
    if (
      event.target.closest(
        '[role="dialog"],[role="menu"],button,md-icon-button,md-list-item,md-filled-button,md-filled-tonal-button,nav',
      )
    ) {
      return;
    }
    clearFocus();
    setPanel(null);
  }

  return (
    <div className="mw-shell" onPointerDown={onPointerDown}>
      <WallpaperBackdrop className="mw-wallpaper pointer-events-none absolute inset-0 bg-cover bg-center" />

      <aside
        className={`mw-drawer backdrop-filter ${collapsed ? "is-collapsed" : ""}`}
        aria-label="Material Web navigation"
      >
        <div className="mw-brand">
          <span className="mw-brand-mark">
            <Image
              src="/brand/nocodeserver-mark-v3.png"
              alt="NoCode Server"
              width={54}
              height={44}
              priority
            />
          </span>
          <md-icon-button
            className="mw-collapse-button"
            aria-label={collapsed ? "Expand navigation" : "Collapse navigation"}
            title={collapsed ? "Expand navigation" : "Collapse navigation"}
            aria-expanded={!collapsed}
            onClick={toggleNavigation}
          >
            {collapsed ? <PanelLeftOpen size={18} /> : <PanelLeftClose size={18} />}
          </md-icon-button>
        </div>

        <section className="mw-section" aria-labelledby="mw-workspaces">
          <h2 className="mw-section-title" id="mw-workspaces">
            Navigate
          </h2>
          <md-list className="mw-drawer-list" aria-label="Workspace navigation">
            <md-list-item
              type="button"
              className="mw-nav-item"
              aria-current={!activeApp ? "page" : undefined}
              onClick={() => {
                setPanel(null);
                clearFocus();
              }}
            >
              <span slot="start" className="mw-nav-icon">
                <Gauge size={18} aria-hidden />
              </span>
              <div slot="headline">Overview</div>
              <div slot="supporting-text">Fleet and activity</div>
            </md-list-item>
            <md-list-item
              type="button"
              className="mw-nav-item"
              aria-current={activeApp === "servers" ? "page" : undefined}
              onClick={() => openWindow("servers")}
            >
              <span slot="start" className="mw-nav-icon">
                <Server size={18} aria-hidden />
              </span>
              <div slot="headline">Servers</div>
              <div slot="supporting-text">Connections</div>
            </md-list-item>
            <md-list-item
              type="button"
              className="mw-nav-item"
              aria-current={activeApp === "files" ? "page" : undefined}
              onClick={() => openWindow("files")}
            >
              <span slot="start" className="mw-nav-icon">
                <FileText size={18} aria-hidden />
              </span>
              <div slot="headline">Files</div>
              <div slot="supporting-text">Remote storage</div>
            </md-list-item>
            <md-list-item
              type="button"
              className="mw-nav-item"
              aria-current={activeApp === "terminal" ? "page" : undefined}
              onClick={() => openWindow("terminal")}
            >
              <span slot="start" className="mw-nav-icon">
                <Terminal size={18} aria-hidden />
              </span>
              <div slot="headline">Terminal</div>
              <div slot="supporting-text">Shell access</div>
            </md-list-item>
          </md-list>
        </section>

        <section className="mw-section" aria-labelledby="mw-services">
          <h2 className="mw-section-title" id="mw-services">
            Services
          </h2>
          <md-list className="mw-drawer-list" aria-label="Service navigation">
            {(
              [
                ["dashboard", "Monitor", "System metrics", Activity],
                ["domains", "Ports", "Services & scripts", Globe2],
                ["databases", "Databases", "Data services", Database],
              ] as const
            ).map(([id, label, supporting, Icon]) => {
              const badge = formatDockBadge(activity.badges[id as DockAppId] || 0);
              return (
                <md-list-item
                  key={id}
                  type="button"
                  className="mw-nav-item"
                  aria-current={activeApp === id ? "page" : undefined}
                  onClick={() => openWindow(id)}
                >
                  <span slot="start" className="mw-nav-icon" title={label}>
                    <Icon size={18} aria-hidden />
                  </span>
                  <div slot="headline">{label}</div>
                  <div slot="supporting-text">{supporting}</div>
                  {badge ? (
                    <span slot="end" className="mw-nav-badge">
                      {badge}
                    </span>
                  ) : null}
                </md-list-item>
              );
            })}
          </md-list>
        </section>

        <div className="mw-drawer-spacer" />
        <div className="mw-utility-row">
          <md-icon-button
            className="mw-nav-button"
            aria-label={theme === "dark" ? "Light mode" : "Dark mode"}
            title={theme === "dark" ? "Light mode" : "Dark mode"}
            aria-pressed={theme === "light"}
            onClick={toggleTheme}
          >
            {theme === "dark" ? <Sun size={18} /> : <Moon size={18} />}
          </md-icon-button>
          <md-icon-button
            className="mw-nav-button"
            aria-label="Quick settings"
            title="Quick settings"
            onClick={() => toggle("settings")}
          >
            <SlidersHorizontal size={18} />
          </md-icon-button>
          <md-icon-button
            className="mw-nav-button"
            aria-label="Command palette"
            title="Command palette"
            onClick={() => toggle("launcher")}
          >
            <Command size={18} />
          </md-icon-button>
        </div>
      </aside>

      <header className="mw-header backdrop-filter">
        <div className="mw-header-context">
          <p className="mw-header-kicker">Operations workspace</p>
          <h1>Server room</h1>
        </div>
        <button
          type="button"
          className="mw-search-button"
          aria-label="Search servers, files, actions"
          onClick={() => toggle("launcher")}
        >
          <Search size={16} aria-hidden />
          <span>Search servers, files, actions</span>
          <kbd>{modifierKey()}K</kbd>
        </button>
        <div className="mw-header-side" aria-label="Workspace status">
          <ConnectAIButton />
          <div className="mw-metric mw-metric-accent">
            <span>Local time</span>
            <strong>{clock}</strong>
          </div>
          <div className="mw-metric">
            <span>Windows</span>
            <strong>{windows.length}</strong>
          </div>
          <div className="mw-metric">
            <span>Surface</span>
            <strong>{prefs.surfaceMode === "glass" ? "Glass" : "Current"}</strong>
          </div>
        </div>
      </header>

      <main className="mw-stage backdrop-filter">
        <div className="mw-stage-bar">
          <span className="mw-stage-label">Apps</span>
          <div
            className="mw-app-strip"
            aria-label="Open applications"
            title="Open or close applications"
          >
            {apps.map((id) => {
              const running = windows.some((item) => item.app === id);
              return (
                <md-filled-tonal-button
                  key={id}
                  className="mw-app-chip"
                  aria-label={appTitle(id)}
                  title={appTitle(id)}
                  aria-pressed={running}
                  onClick={() => toggleDockApp(id)}
                >
                  {appTitle(id)}
                </md-filled-tonal-button>
              );
            })}
          </div>
        </div>
        <div className="mw-workspace" role="application" aria-label="Server desktop">
          <div className="mw-shortcuts">
            <DesktopShortcuts serverId="nocodeserver" />
          </div>
          <WindowManager />
        </div>
      </main>

      <aside className="mw-status backdrop-filter" aria-label="Session details">
        <div className="mw-status-head">
          <h2>Session</h2>
          <span className="mw-live">
            <i aria-hidden /> Live
          </span>
        </div>
        <div className="mw-status-metrics">
          <div>
            <span>Windows</span>
            <strong>{windows.length}</strong>
          </div>
          <div>
            <span>Apps</span>
            <strong>{runningApps}</strong>
          </div>
        </div>
        <md-divider />
        <div className="mw-status-rows" aria-label="Open windows">
          {windows.length ? (
            windows.map((item) => (
              <button
                key={item.id}
                type="button"
                className="mw-status-row"
                aria-current={item.id === focusedId ? "true" : undefined}
                onClick={() => focusWindow(item.id)}
              >
                <span className={`mw-status-dot ${item.minimized ? "is-min" : ""}`} aria-hidden />
                <span className="mw-status-row-copy">
                  <strong>{item.title}</strong>
                  <small>
                    {appTitle(item.app)} · {item.minimized ? "Minimized" : "Open"}
                  </small>
                </span>
              </button>
            ))
          ) : (
            <p className="mw-status-empty">
              No windows open. Press {modifierKey()}K to launch an app.
            </p>
          )}
        </div>
        <div className="mw-drawer-spacer" />
        <md-divider />
        <div className="mw-hints">
          <span>{modifierKey()}K palette</span>
          <span>{modifierKey()}, settings</span>
          <span>{modifierKey()}W close</span>
        </div>
      </aside>

      {panel === "launcher" ? (
        <Launcher
          apps={apps}
          onOpen={(id) => {
            toggleDockApp(id);
            setPanel(null);
          }}
          onClose={() => setPanel(null)}
        />
      ) : null}
      {panel === "settings" ? (
        <Panel title="Quick settings" onClose={() => setPanel(null)} className="mw-panel-settings">
          <AppearanceSettings />
        </Panel>
      ) : null}
    </div>
  );
}

function Launcher({
  apps,
  onOpen,
  onClose,
}: {
  apps: AppId[];
  onOpen: (id: AppId) => void;
  onClose: () => void;
}) {
  const [group, setGroup] = useState(0);
  const [query, setQuery] = useState("");
  const tabsRef = useRef<HTMLElement>(null);
  const needle = query.trim().replace(/\s+/g, " ").toLowerCase();
  const visible = APP_GROUPS[group].apps
    .filter((id) => apps.includes(id))
    .filter((id) => (needle ? appTitle(id).toLowerCase().includes(needle) : true));

  useEffect(() => {
    const tabs = tabsRef.current;
    if (!tabs) return;
    const onTabsChange = (event: Event) => {
      const next = (event.target as HTMLElement & { activeTabIndex?: number }).activeTabIndex;
      if (typeof next === "number") setGroup(next);
    };
    tabs.addEventListener("change", onTabsChange);
    return () => tabs.removeEventListener("change", onTabsChange);
  }, []);

  return (
    <div className="mw-panel-overlay" onClick={onClose}>
      <Panel title="Command palette" onClose={onClose}>
        <div className="mw-launcher-head">
          <Search size={18} aria-hidden />
          <md-outlined-text-field
            label="Jump to"
            type="search"
            aria-label="Search applications"
            onInput={(event) =>
              setQuery((event.target as HTMLElement & { value?: string }).value ?? "")
            }
          />
          <kbd>ESC</kbd>
        </div>
        <md-tabs ref={tabsRef} className="mw-launcher-tabs" activeTabIndex={group}>
          {APP_GROUPS.map((item, index) => (
            <md-primary-tab key={item.label} className="mw-primary-tab" active={index === group}>
              {item.label}
            </md-primary-tab>
          ))}
        </md-tabs>
        <md-divider />
        <md-list
          className="mw-launcher-list"
          aria-label={`${APP_GROUPS[group].label} applications`}
        >
          {visible.map((id) => {
            const Icon = APP_ICONS[id];
            return (
              <md-list-item
                key={id}
                type="button"
                className="mw-launcher-item"
                onClick={() => onOpen(id)}
              >
                <span slot="start">
                  <Icon size={18} aria-hidden />
                </span>
                <div slot="headline">{appTitle(id)}</div>
                <div slot="supporting-text">{id}</div>
              </md-list-item>
            );
          })}
        </md-list>
        {visible.length === 0 ? (
          <p className="mw-launcher-empty">No apps match “{query.trim()}”.</p>
        ) : null}
        <md-filled-button className="mw-launcher-action" onClick={onClose}>
          Done
        </md-filled-button>
      </Panel>
    </div>
  );
}

function Panel({
  title,
  children,
  onClose,
  className,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
  className?: string;
}) {
  return (
    <div
      className={`mw-panel backdrop-filter ${className ?? ""}`}
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onClick={(event) => event.stopPropagation()}
    >
      <md-elevation className="mw-elevation" elevation={3} />
      <div className="mw-panel-head">
        <h2>{title}</h2>
        <md-icon-button aria-label={`Close ${title}`} onClick={onClose}>
          <X size={18} />
        </md-icon-button>
      </div>
      {children}
    </div>
  );
}
