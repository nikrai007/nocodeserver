"use client";

import { ServerIcon } from "@/src/components/servers/ServerIcon";
import { SERVER_DROP_ATTR } from "@/src/components/apps/files/use-file-move-drag";
import { FavoritesSection } from "@/src/components/apps/files/FavoritesSection";
import { TitlebarTrafficLights, useTitlebarProps } from "@/src/components/window/window-chrome";
import { APP_ICONS } from "@/src/lib/app-icons";
import { APP_META } from "@/src/data/apps";
import { isSampleServer } from "@/src/lib/sample-servers";
import { useServerFavorites, type Favorite } from "@/src/lib/files/favorites";
import type { Server } from "@/src/lib/servers";

const itemClass =
  "ncs-finder-nav-item flex w-full items-center gap-2.5 rounded-[7px] px-2.5 py-[5px] text-left text-[13px] outline-none focus-visible:ring-2 focus-visible:ring-sky-400";

/** Finder sidebar: window controls, servers, and one Favorites section. */
export function FilesSidebar({
  path,
  homePath,
  servers,
  activeId,
  onSelectServer,
  onOpenFavorite,
  onOpenApplications,
  applicationsActive = false,
}: {
  path: string;
  homePath: string;
  servers: Server[];
  activeId: string;
  onSelectServer: (id: string) => void;
  onOpenFavorite: (favorite: Favorite) => void;
  onOpenApplications?: () => void;
  applicationsActive?: boolean;
}) {
  const titlebar = useTitlebarProps();
  const favorites = useServerFavorites(activeId || "none");
  const ApplicationsIcon = APP_ICONS.applications;
  const canAddFavorite =
    path !== "~" &&
    !favorites.favorites.some((favorite) => favorite.path === path || favorite.path === `/${path}`);

  return (
    <aside className="ncs-finder-sidebar flex w-[200px] shrink-0 flex-col select-none">
      <div className="flex h-[52px] shrink-0 items-center px-4" {...titlebar}>
        <TitlebarTrafficLights />
      </div>
      <nav aria-label="Places" className="min-h-0 flex-1 overflow-y-auto px-2.5 pb-4">
        <div className="mb-4">
          <p className="text-[var(--finder-section)] px-2.5 pb-1 text-[11px] font-semibold tracking-wide uppercase">
            Servers
          </p>
          {servers.length === 0 ? (
            <p className="px-2.5 py-1 text-[12px] text-white/40">No connected servers</p>
          ) : (
            <ul className="space-y-px">
              {servers.map((server) => {
                const active = server.id === activeId;
                return (
                  <li key={server.id}>
                    <button
                      type="button"
                      {...{ [SERVER_DROP_ATTR]: server.id }}
                      aria-current={active ? "page" : undefined}
                      data-active={active}
                      title={
                        isSampleServer(server.id)
                          ? `${server.name} is preview data, so its files stay in this browser`
                          : `Drop files to copy them to ${server.name}`
                      }
                      className={itemClass}
                      onClick={() => onSelectServer(server.id)}
                    >
                      <ServerIcon
                        iconId={server.iconId}
                        customIcon={server.customIcon}
                        serverId={server.id}
                        updatedAt={server.updatedAt}
                        size={16}
                      />
                      <span className="truncate">{server.name}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
        <FavoritesSection
          path={path}
          homePath={homePath}
          favorites={favorites.favorites}
          groups={favorites.groups}
          collapsed={favorites.collapsed}
          canAdd={canAddFavorite}
          actions={{
            onOpen: onOpenFavorite,
            onAddToFavorites: () => favorites.addFavorite(path),
            onNewGroup: (name) => favorites.addGroup(name),
            onRenameFavorite: (id, label) => favorites.renameFavorite(id, label),
            onRemoveFavorite: (id) => favorites.removeFavorite(id),
            onMoveFavorite: (id, groupId) => favorites.moveFavorite(id, groupId),
            onRenameGroup: (id, name) => favorites.renameGroup(id, name),
            onDeleteGroup: (id) => favorites.removeGroup(id),
            onToggleGroup: (id) => favorites.toggleGroup(id),
          }}
        />
        {onOpenApplications ? (
          <div className="mt-4">
            <button
              type="button"
              className={itemClass}
              data-active={applicationsActive}
              aria-current={applicationsActive ? "page" : undefined}
              onClick={onOpenApplications}
              title="Open Applications"
            >
              <ApplicationsIcon size={16} aria-hidden />
              <span className="truncate">Applications</span>
            </button>
          </div>
        ) : null}
      </nav>
    </aside>
  );
}
