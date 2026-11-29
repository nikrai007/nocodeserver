"use client";

import {
  Plus,
  Star,
  House,
  Clock3,
  Settings2,
  Layers,
  ScrollText,
  Folder,
  FolderOpen,
  ChevronRight,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useState, type MouseEvent } from "react";
import { FILE_DROP_ATTR } from "@/src/components/apps/files/use-file-move-drag";
import { MenuList, type MenuEntry } from "@/src/components/apps/files/FileContextMenu";
import { PageLayer } from "@/src/components/window/window-chrome";
import { createPortal } from "react-dom";
import {
  ROOT_FAVORITE_ID,
  UNGROUPED_ID,
  type Favorite,
  type FavoriteGroup,
} from "@/src/lib/files/favorites";

type FavoriteActions = {
  onOpen: (favorite: Favorite) => void;
  onAddToFavorites: () => void;
  onNewGroup: (name: string) => boolean;
  onRenameFavorite: (id: string, label: string) => void;
  onRemoveFavorite: (id: string) => void;
  onMoveFavorite: (id: string, groupId: string) => void;
  onRenameGroup: (id: string, name: string) => boolean;
  onDeleteGroup: (id: string) => void;
  onToggleGroup: (id: string) => void;
};

type Anchor = { x: number; y: number };

type Popover =
  | (Anchor & { kind: "favorite"; favorite: Favorite })
  | (Anchor & { kind: "group"; group: FavoriteGroup })
  | (Anchor & { kind: "section" })
  | (Anchor & { kind: "renameFavorite"; favorite: Favorite })
  | (Anchor & { kind: "renameGroup"; group: FavoriteGroup })
  | (Anchor & { kind: "newGroup" })
  | (Anchor & { kind: "moveFavorite"; favorite: Favorite });

type MenuPopover = Extract<Popover, { kind: "favorite" | "group" | "section" }>;

type FormPopover = Extract<Popover, { kind: "renameFavorite" | "renameGroup" | "newGroup" }>;

const itemClass =
  "ncs-finder-nav-item flex w-full items-center gap-2.5 rounded-[7px] px-2.5 py-[5px] text-left text-[13px] outline-none focus-visible:ring-2 focus-visible:ring-sky-400";

const FAVORITE_ICONS: Record<string, typeof Folder> = {
  [ROOT_FAVORITE_ID]: Star,
  "default-home": House,
  "default-tmp": Clock3,
  "default-etc": Settings2,
  "default-var": Layers,
  "default-logs": ScrollText,
};

function isMenuPopover(popover: Popover): popover is MenuPopover {
  return popover.kind === "favorite" || popover.kind === "group" || popover.kind === "section";
}

function isFormPopover(popover: Popover): popover is FormPopover {
  return (
    popover.kind === "renameFavorite" ||
    popover.kind === "renameGroup" ||
    popover.kind === "newGroup"
  );
}

/** Keeps a popover inside the viewport. */
function clamp(x: number, y: number, width: number, height: number) {
  const margin = 8;
  return {
    left: Math.max(margin, Math.min(x, window.innerWidth - width - margin)),
    top: Math.max(margin, Math.min(y, window.innerHeight - height - margin)),
  };
}

export function FavoritesSection({
  path,
  homePath,
  favorites,
  groups,
  collapsed,
  canAdd,
  actions,
}: {
  path: string;
  homePath: string;
  favorites: Favorite[];
  groups: FavoriteGroup[];
  collapsed: Record<string, boolean>;
  canAdd: boolean;
  actions: FavoriteActions;
}) {
  const [popover, setPopover] = useState<Popover | null>(null);
  const [draft, setDraft] = useState("");
  const [message, setMessage] = useState<string | null>(null);

  const close = useCallback(() => {
    setPopover(null);
    setDraft("");
    setMessage(null);
  }, []);

  // Menus and forms are transient: an outside click or Escape dismisses them.
  // The listener attaches on the next tick so the click that opened the
  // popover does not immediately close it.
  useEffect(() => {
    if (!popover) return;
    function onMouseDown(event: globalThis.MouseEvent) {
      const target = event.target as Element | null;
      if (target?.closest?.("[data-favorites-popover]")) return;
      close();
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key !== "Escape") return;
      event.stopPropagation();
      close();
    }
    const timer = window.setTimeout(() => {
      document.addEventListener("mousedown", onMouseDown);
      document.addEventListener("keydown", onKeyDown);
    }, 0);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("mousedown", onMouseDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [popover, close]);

  function openMenu(event: MouseEvent, next: Popover) {
    event.preventDefault();
    event.stopPropagation();
    setPopover(next);
    setDraft("");
    setMessage(null);
  }

  const goToForm = useCallback((next: Popover) => {
    setMessage(null);
    setDraft(
      next.kind === "renameFavorite"
        ? next.favorite.label
        : next.kind === "renameGroup"
          ? next.group.name
          : "",
    );
    setPopover(next);
  }, []);

  function runForm() {
    if (!popover || !isFormPopover(popover)) return;
    const value = draft.trim();
    if (!value) {
      setMessage("Name cannot be empty.");
      return;
    }
    if (popover.kind === "newGroup") {
      if (!actions.onNewGroup(value)) {
        setMessage("A group with this name already exists.");
        return;
      }
    } else if (popover.kind === "renameFavorite") {
      actions.onRenameFavorite(popover.favorite.id, value);
    } else if (!actions.onRenameGroup(popover.group.id, value)) {
      setMessage("A group with this name already exists.");
      return;
    }
    close();
  }

  function renderFavorite(favorite: Favorite) {
    const Icon = FAVORITE_ICONS[favorite.id] ?? Folder;
    // "~" is stored unresolved; compare it against the server's real home.
    const resolved = favorite.path === "~" ? homePath : favorite.path;
    const active = resolved === path;
    const isRoot = favorite.id === ROOT_FAVORITE_ID;
    return (
      <li key={favorite.id}>
        <button
          type="button"
          {...{ [FILE_DROP_ATTR]: resolved }}
          aria-label={`Favorite: ${favorite.label}`}
          aria-current={active ? "page" : undefined}
          data-active={active}
          title={resolved}
          className={itemClass}
          onClick={() => {
            close();
            actions.onOpen(favorite);
          }}
          onContextMenu={(event) => {
            if (isRoot) return;
            openMenu(event, {
              kind: "favorite",
              x: event.clientX,
              y: event.clientY,
              favorite,
            });
          }}
        >
          <Icon
            aria-hidden
            className="text-[var(--finder-accent)] size-4 shrink-0"
            strokeWidth={1.8}
          />
          <span className="truncate">{favorite.label}</span>
        </button>
      </li>
    );
  }

  function renderGroup(group: FavoriteGroup, items: Favorite[]) {
    const isCollapsed = Boolean(collapsed[group.id]);
    return (
      <div className="mb-2" key={group.id}>
        <button
          type="button"
          aria-expanded={!isCollapsed}
          className={itemClass}
          onClick={() => actions.onToggleGroup(group.id)}
          onContextMenu={(event) =>
            openMenu(event, { kind: "group", x: event.clientX, y: event.clientY, group })
          }
        >
          <ChevronRight
            aria-hidden
            className={`size-3.5 shrink-0 text-[var(--finder-section)] transition-transform ${isCollapsed ? "" : "rotate-90"}`}
            strokeWidth={2}
          />
          {isCollapsed ? (
            <Folder
              aria-hidden
              className="text-[var(--finder-accent)] size-4 shrink-0"
              strokeWidth={1.8}
            />
          ) : (
            <FolderOpen
              aria-hidden
              className="text-[var(--finder-accent)] size-4 shrink-0"
              strokeWidth={1.8}
            />
          )}
          <span className="truncate">{group.name}</span>
        </button>
        {!isCollapsed && items.length > 0 ? (
          <ul className="space-y-px pl-3">{items.map(renderFavorite)}</ul>
        ) : null}
      </div>
    );
  }

  const ungrouped = useMemo(
    () => favorites.filter((favorite) => favorite.groupId === UNGROUPED_ID),
    [favorites],
  );
  const grouped = useMemo(
    () =>
      groups.map((group) => ({
        group,
        items: favorites.filter((favorite) => favorite.groupId === group.id),
      })),
    [favorites, groups],
  );
  const menu = useMemo(
    () =>
      popover && isMenuPopover(popover) ? menuEntries(popover, actions, goToForm, close) : null,
    [popover, actions, goToForm, close],
  );

  const form = popover && isFormPopover(popover) ? popover : null;
  const formAnchor = form ? clamp(form.x, form.y, 240, 140) : null;
  const menuAnchor =
    popover && isMenuPopover(popover) ? clamp(popover.x, popover.y, 210, 140) : null;
  const moveAnchor =
    popover?.kind === "moveFavorite" ? clamp(popover.x, popover.y, 240, 120) : null;

  return (
    <div className="mb-4">
      <div className="flex items-center justify-between px-2.5 pb-1">
        <p className="text-[var(--finder-section)] text-[11px] font-semibold tracking-wide uppercase">
          Favorites
        </p>
        <div className="flex items-center gap-1">
          {canAdd ? (
            <button
              type="button"
              title="Add current folder to Favorites"
              aria-label="Add current folder to Favorites"
              className="ncs-finder-nav-item rounded p-1 text-[var(--finder-section)] outline-none focus-visible:ring-2 focus-visible:ring-sky-400"
              onClick={() => {
                close();
                actions.onAddToFavorites();
              }}
            >
              <Plus aria-hidden className="size-3.5" strokeWidth={2} />
            </button>
          ) : null}
          <button
            type="button"
            title="Favorites options"
            aria-label="Favorites options"
            className="ncs-finder-nav-item rounded p-1 text-[var(--finder-section)] outline-none focus-visible:ring-2 focus-visible:ring-sky-400"
            onClick={(event) =>
              openMenu(event, { kind: "section", x: event.clientX, y: event.clientY })
            }
          >
            <span aria-hidden className="block text-[13px] leading-3">
              •••
            </span>
          </button>
        </div>
      </div>
      {ungrouped.length > 0 ? (
        <ul className="space-y-px">{ungrouped.map(renderFavorite)}</ul>
      ) : null}
      {grouped.map(({ group, items }) => renderGroup(group, items))}
      {favorites.length === 0 ? (
        <p className="px-2.5 py-1 text-[12px] text-white/40">No favorites yet</p>
      ) : null}
      {menu && popover && isMenuPopover(popover) ? (
        <PageLayer>
          <div data-favorites-popover>
            <MenuList
              label="Favorite actions"
              actions={menu}
              onClose={close}
              closeAfterRun={false}
              className="fixed"
              style={menuAnchor!}
            />
          </div>
        </PageLayer>
      ) : null}
      {form && formAnchor
        ? createPortal(
            <form
              data-favorites-popover
              className="ncs-menu fixed z-[80] w-60 rounded-[10px] border p-2 text-[13px] shadow-2xl backdrop-blur-xl"
              style={formAnchor}
              onSubmit={(event) => {
                event.preventDefault();
                runForm();
              }}
            >
              <label className="ncs-finder-muted mb-1 block" htmlFor="favorite-name-input">
                {form.kind === "newGroup"
                  ? "Group name"
                  : form.kind === "renameGroup"
                    ? "Rename group"
                    : "Rename favorite"}
              </label>
              <input
                id="favorite-name-input"
                aria-label={
                  form.kind === "newGroup"
                    ? "Group name"
                    : form.kind === "renameGroup"
                      ? "Rename group"
                      : "Rename favorite"
                }
                autoFocus
                className="ncs-input w-full rounded-md px-2 py-1 outline-none focus:ring-2 focus:ring-sky-400"
                value={draft}
                onChange={(event) => {
                  setDraft(event.target.value);
                  setMessage(null);
                }}
              />
              {message ? (
                <p className="mt-1 text-[12px] text-red-500" role="alert">
                  {message}
                </p>
              ) : null}
              <div className="mt-2 flex justify-end gap-2">
                <button
                  type="button"
                  className="ncs-finder-nav-item rounded px-2 py-1"
                  onClick={close}
                >
                  Cancel
                </button>
                <button type="submit" className="ncs-finder-nav-item rounded px-2 py-1">
                  Save
                </button>
              </div>
            </form>,
            document.body,
          )
        : null}
      {popover && popover.kind === "moveFavorite" ? (
        <PageLayer>
          <div
            data-favorites-popover
            className="ncs-menu fixed z-[80] w-60 rounded-[10px] border p-2 text-[13px] shadow-2xl backdrop-blur-xl"
            style={moveAnchor!}
          >
            <p className="ncs-finder-muted px-2.5 pb-1 text-[11px] font-semibold uppercase">
              Move to Group
            </p>
            <button
              type="button"
              className={itemClass}
              onClick={() => {
                actions.onMoveFavorite(popover.favorite.id, UNGROUPED_ID);
                close();
              }}
            >
              Ungrouped
            </button>
            {groups.map((group) => (
              <button
                type="button"
                key={group.id}
                className={itemClass}
                onClick={() => {
                  actions.onMoveFavorite(popover.favorite.id, group.id);
                  close();
                }}
              >
                {group.name}
              </button>
            ))}
            <button type="button" className={`${itemClass} mt-1`} onClick={close}>
              Cancel
            </button>
          </div>
        </PageLayer>
      ) : null}
    </div>
  );
}

function menuEntries(
  popover: MenuPopover,
  actions: FavoriteActions,
  goToForm: (next: Popover) => void,
  close: () => void,
): MenuEntry[] {
  const { x, y } = popover;
  if (popover.kind === "section") {
    return [{ label: "New Group", run: () => goToForm({ kind: "newGroup", x, y }) }];
  }
  if (popover.kind === "group") {
    return [
      {
        label: "Rename Group",
        run: () => goToForm({ kind: "renameGroup", x, y, group: popover.group }),
      },
      {
        label: "Delete Group",
        run: () => {
          actions.onDeleteGroup(popover.group.id);
          close();
        },
        destructive: true,
      },
    ];
  }
  const isRoot = popover.favorite.id === ROOT_FAVORITE_ID;
  return isRoot
    ? []
    : [
        {
          label: "Rename",
          run: () => goToForm({ kind: "renameFavorite", x, y, favorite: popover.favorite }),
        },
        {
          label: "Move to Group",
          run: () => goToForm({ kind: "moveFavorite", x, y, favorite: popover.favorite }),
        },
        {
          label: "Remove from Favorites",
          run: () => {
            actions.onRemoveFavorite(popover.favorite.id);
            close();
          },
          destructive: true,
        },
      ];
}
