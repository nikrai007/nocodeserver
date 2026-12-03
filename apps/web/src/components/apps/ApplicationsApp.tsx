"use client";

import { useEffect, useMemo, useState } from "react";
import { WidgetCatalog } from "@/src/components/studio/WidgetCatalog";
import { Search } from "lucide-react";
import { useWindowManager } from "@/src/components/window/window-context";
import { CATALOG_APP_IDS, APP_META, type AppId } from "@/src/data/apps";
import { APP_ICONS } from "@/src/lib/app-icons";
import { useHiddenApps } from "@/src/lib/hidden-apps";
import { useSelectedServer } from "@/src/lib/session";
import { hostedAuthEnabled } from "@/src/lib/hosted-auth";

// The catalogue lists installed apps; it doesn't list itself.
const INSTALLED_APP_IDS: AppId[] = CATALOG_APP_IDS.filter((id) => id !== "applications");

type MenuState = { app: AppId; x: number; y: number };

/** Launchpad-style gallery in its own window: icon grid, names underneath, click to launch.
 *  Right-click changes visibility only — core app definitions are never uninstalled. */
export function ApplicationsApp() {
  const { openWindow } = useWindowManager();
  const server = useSelectedServer();
  const visibilityScope = hostedAuthEnabled() ? "your account" : "this connection";
  const { hidden, hide, showAll, hiddenIds } = useHiddenApps(server?.id ?? "local");
  const [query, setQuery] = useState("");
  const [menu, setMenu] = useState<MenuState | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    if (!notice) return undefined;
    const timer = window.setTimeout(() => setNotice(null), 2200);
    return () => window.clearTimeout(timer);
  }, [notice]);

  useEffect(() => {
    if (!menu) return undefined;
    function close() {
      setMenu(null);
    }
    window.addEventListener("pointerdown", close);
    window.addEventListener("keydown", close);
    return () => {
      window.removeEventListener("pointerdown", close);
      window.removeEventListener("keydown", close);
    };
  }, [menu]);

  const apps = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return INSTALLED_APP_IDS.filter((id) => !hidden.has(id)).filter(
      (id) => !needle || APP_META[id].title.toLowerCase().includes(needle),
    );
  }, [hidden, query]);

  return (
    <div className="ncs-app relative flex h-full min-h-0 flex-col text-[var(--finder-text)]">
      <div className="flex shrink-0 flex-col gap-2.5 px-5 pt-3.5 pb-3">
        <div className="flex items-baseline justify-between gap-3">
          <h2 className="text-[14px] font-semibold tracking-tight">Applications</h2>
          <span className="shrink-0 text-[11px] ncs-finder-muted">
            {apps.length} {apps.length === 1 ? "app" : "apps"}
          </span>
        </div>
        <label className="relative flex w-full max-w-[240px] items-center">
          <Search
            size={13}
            aria-hidden
            className="pointer-events-none absolute left-2.5 text-[var(--finder-muted)]"
          />
          <span className="sr-only">Search apps</span>
          <input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Search"
            aria-label="Search apps"
            className="ncs-finder-search w-full rounded-md py-1 pr-2 pl-7 text-[12px] outline-none focus-visible:ring-2 focus-visible:ring-sky-400"
          />
        </label>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 pb-6">
        <WidgetCatalog query={query} />
        {apps.length === 0 ? (
          <div className="flex flex-col items-center gap-3 px-2 py-10 text-center">
            <p className="text-[12px] ncs-finder-muted">No apps match that name.</p>
            {hiddenIds.length > 0 ? (
              <button
                type="button"
                onClick={() => {
                  showAll();
                  setNotice(`All apps restored for ${visibilityScope}`);
                }}
                className="ncs-card rounded-full px-3 py-1 text-[11.5px]"
              >
                Restore all apps
              </button>
            ) : null}
          </div>
        ) : (
          <ul
            aria-label="Application list"
            className="grid grid-cols-[repeat(auto-fill,minmax(104px,1fr))] content-start gap-x-1.5 gap-y-5 pt-1"
          >
            {apps.map((id) => {
              const Icon = APP_ICONS[id];
              const meta = APP_META[id];
              return (
                <li key={id} className="flex justify-center">
                  <button
                    type="button"
                    aria-label={meta.title}
                    title={meta.title}
                    onClick={() => openWindow(id)}
                    onContextMenu={(event) => {
                      event.preventDefault();
                      setMenu({
                        app: id,
                        x: Math.min(event.clientX, window.innerWidth - 200),
                        y: Math.min(event.clientY, window.innerHeight - 80),
                      });
                    }}
                    className="group flex w-full flex-col items-center gap-1.5 rounded-[12px] px-1 py-2 outline-none transition-colors hover:bg-[var(--finder-nav-hover)] focus-visible:ring-2 focus-visible:ring-sky-400"
                  >
                    <span className="relative flex size-[56px] items-center justify-center drop-shadow-[0_3px_7px_rgba(0,0,0,0.38)] transition-transform duration-200 group-hover:scale-[1.05] group-active:scale-[0.97]">
                      <Icon size={56} />
                      {meta.available ? null : (
                        <span className="absolute -right-1 -bottom-1 rounded-full bg-black/65 px-1.5 py-px text-[9px] font-semibold tracking-wide text-white/85 uppercase">
                          Soon
                        </span>
                      )}
                    </span>
                    <span className="line-clamp-2 max-w-full text-center text-[11.5px] leading-[14px] break-words">
                      {meta.title}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </div>

      {hiddenIds.length > 0 ? (
        <div className="flex shrink-0 items-center justify-center gap-3 border-t border-[var(--finder-hairline)] px-4 py-2">
          <p className="text-[11px] ncs-finder-muted">
            {hiddenIds.length} hidden {hostedAuthEnabled() ? "for your account" : "on this connection"}
          </p>
          <button
            type="button"
            onClick={() => {
              showAll();
              setNotice(`All apps restored for ${visibilityScope}`);
            }}
            className="ncs-card rounded-full px-2.5 py-0.5 text-[11px]"
          >
            Restore all
          </button>
        </div>
      ) : null}

      {menu ? (
        <div
          role="menu"
          aria-label={`${APP_META[menu.app].title} options`}
          className="ncs-menu fixed z-80 min-w-[176px] overflow-hidden rounded-[10px] border p-1 text-[13px] shadow-2xl"
          style={{ left: menu.x, top: menu.y }}
          onPointerDown={(event) => event.stopPropagation()}
        >
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              setMenu(null);
              openWindow(menu.app);
            }}
            className="block w-full rounded-[5px] px-2.5 py-1 text-left outline-none hover:bg-[var(--finder-accent)] hover:text-white"
          >
            Open
          </button>
          <button
            type="button"
            role="menuitem"
            disabled={hiddenIds.length === 0}
            onClick={() => {
              showAll();
              setMenu(null);
              setNotice(`All apps restored for ${visibilityScope}`);
            }}
            className="block w-full rounded-[5px] px-2.5 py-1 text-left outline-none enabled:hover:bg-[var(--finder-accent)] enabled:hover:text-white disabled:opacity-40"
          >
            Show all apps
          </button>
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              const title = APP_META[menu.app].title;
              hide(menu.app);
              setMenu(null);
              setNotice(`${title} hidden for ${visibilityScope}`);
            }}
            className="block w-full rounded-[5px] px-2.5 py-1 text-left text-[#c33] outline-none hover:bg-[#d9483f] hover:text-white"
          >
            Hide for {visibilityScope}
          </button>
        </div>
      ) : null}

      {notice ? (
        <div
          role="status"
          className="pointer-events-none absolute bottom-3 left-1/2 z-80 -translate-x-1/2 rounded-full border border-black/10 bg-black/80 px-3.5 py-1 text-[11.5px] text-white/95 backdrop-blur"
        >
          {notice}
        </div>
      ) : null}
    </div>
  );
}
