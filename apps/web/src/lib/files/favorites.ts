"use client";

import { preferenceStorage } from "@/src/lib/preference-storage";

import { useMemo, useSyncExternalStore } from "react";

const STORAGE_KEY = "nocodeserver-files-favorites";
const EVENT = "nocodeserver-files-favorites";

export const UNGROUPED_ID = "ungrouped";

export type Favorite = {
  id: string;
  label: string;
  path: string;
  groupId: string;
  kind?: "default" | "custom";
};

export type FavoriteGroup = {
  id: string;
  name: string;
};

export type ServerFavorites = {
  favorites: Favorite[];
  groups: FavoriteGroup[];
  collapsed: Record<string, boolean>;
  removedDefaults?: string[];
};

export const emptyServerFavorites: ServerFavorites = {
  favorites: [],
  groups: [],
  collapsed: {},
  removedDefaults: [],
};

export const ROOT_FAVORITE_ID = "default-root";

export const DEFAULT_FAVORITES: Favorite[] = [
  {
    id: ROOT_FAVORITE_ID,
    label: "Server Files (/)",
    path: "/",
    groupId: UNGROUPED_ID,
    kind: "default",
  },
  { id: "default-home", label: "Home", path: "~", groupId: UNGROUPED_ID, kind: "default" },
  { id: "default-tmp", label: "tmp", path: "/tmp", groupId: UNGROUPED_ID, kind: "default" },
  { id: "default-etc", label: "etc", path: "/etc", groupId: UNGROUPED_ID, kind: "default" },
  { id: "default-var", label: "var", path: "/var", groupId: UNGROUPED_ID, kind: "default" },
  { id: "default-logs", label: "Logs", path: "/var/log", groupId: UNGROUPED_ID, kind: "default" },
];

export function normalizeFavoritePath(path: string): string {
  const normalized = path.replace(/\/+/g, "/").replace(/\/$/, "");
  return normalized || "/";
}

export function normalizeName(name: string): string {
  return name.replace(/\s+/g, " ").trim();
}

function makeId(prefix: string) {
  return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

function isValidString(value: unknown): value is string {
  return typeof value === "string" && value.length > 0 && value.length <= 240;
}

export function parseStore(raw: string): Record<string, ServerFavorites> {
  const store: Record<string, ServerFavorites> = {};
  try {
    const parsed = JSON.parse(raw) as Record<string, unknown>;
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return store;
    for (const [serverId, value] of Object.entries(parsed)) {
      if (!isValidString(serverId) || !value || typeof value !== "object" || Array.isArray(value)) {
        continue;
      }
      const input = value as Partial<ServerFavorites>;
      const groupIds = new Set<string>();
      const groups: FavoriteGroup[] = [];
      if (Array.isArray(input.groups)) {
        for (const group of input.groups) {
          if (!group || typeof group !== "object" || Array.isArray(group)) continue;
          const candidate = group as Partial<FavoriteGroup>;
          const name = typeof candidate.name === "string" ? normalizeName(candidate.name) : "";
          if (
            !isValidString(candidate.id) ||
            candidate.id === UNGROUPED_ID ||
            groupIds.has(candidate.id) ||
            !name ||
            groups.some((item) => item.name.toLowerCase() === name.toLowerCase())
          ) {
            continue;
          }
          groupIds.add(candidate.id);
          groups.push({ id: candidate.id, name });
        }
      }
      const favorites: Favorite[] = [];
      const paths = new Set<string>();
      if (Array.isArray(input.favorites)) {
        for (const favorite of input.favorites) {
          if (!favorite || typeof favorite !== "object" || Array.isArray(favorite)) continue;
          const candidate = favorite as Partial<Favorite>;
          const label = typeof candidate.label === "string" ? normalizeName(candidate.label) : "";
          if (
            !isValidString(candidate.id) ||
            !isValidString(candidate.path) ||
            !(candidate.path.startsWith("/") || candidate.path === "~") ||
            !label
          ) {
            continue;
          }
          const path = normalizeFavoritePath(candidate.path);
          if (paths.has(path)) continue;
          paths.add(path);
          const groupId =
            isValidString(candidate.groupId) && groupIds.has(candidate.groupId)
              ? candidate.groupId
              : UNGROUPED_ID;
          favorites.push({
            id: candidate.id,
            label,
            path,
            groupId,
            kind: candidate.kind === "default" ? "default" : "custom",
          });
        }
      }
      const collapsed: Record<string, boolean> = {};
      if (
        input.collapsed &&
        typeof input.collapsed === "object" &&
        !Array.isArray(input.collapsed)
      ) {
        for (const [key, value] of Object.entries(input.collapsed)) {
          if (isValidString(key) && typeof value === "boolean") collapsed[key] = value;
        }
      }
      const removedDefaults = Array.isArray(input.removedDefaults)
        ? input.removedDefaults.filter(
            (id): id is string =>
              typeof id === "string" && DEFAULT_FAVORITES.some((item) => item.id === id),
          )
        : [];
      store[serverId] = { favorites, groups, collapsed, removedDefaults };
    }
  } catch {
    return store;
  }
  return store;
}

function readStoreRaw() {
  try {
    return preferenceStorage.getItem(STORAGE_KEY) || "{}";
  } catch {
    return "{}";
  }
}

/** Persisted record for one server, without the seeded defaults. */
function readServerRecord(serverId: string): ServerFavorites | undefined {
  return parseStore(readStoreRaw())[serverId];
}

function readServerRaw(serverId: string) {
  const data = readServerRecord(serverId);
  const removedDefaults = data?.removedDefaults || [];
  const defaults = DEFAULT_FAVORITES.filter(
    (item) =>
      !removedDefaults.includes(item.id) && !data?.favorites.some((fav) => fav.id === item.id),
  );
  const base = data || emptyServerFavorites;
  return JSON.stringify({
    ...base,
    favorites: [...defaults, ...base.favorites],
  });
}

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

export function useServerFavorites(serverId: string) {
  const raw = useSyncExternalStore(
    subscribe,
    () => readServerRaw(serverId),
    () => JSON.stringify(emptyServerFavorites),
  );
  const value = useMemo(() => {
    const parsed = JSON.parse(raw) as ServerFavorites;
    return parsed && Array.isArray(parsed.favorites) && Array.isArray(parsed.groups)
      ? parsed
      : emptyServerFavorites;
  }, [raw]);

  function update(next: ServerFavorites) {
    const store = parseStore(readStoreRaw());
    store[serverId] = next;
    try {
      preferenceStorage.setItem(STORAGE_KEY, JSON.stringify(store));
    } catch {
      // Favorites are a UI convenience; ignore unavailable storage.
    }
    emit();
  }

  function addFavorite(path: string, label?: string) {
    const normalized = normalizeFavoritePath(path);
    if (!normalized.startsWith("/") || value.favorites.some((item) => item.path === normalized)) {
      return;
    }
    const name =
      normalizeName(label || "") ||
      (normalized === "/" ? "Server Files" : normalized.split("/").pop() || normalized);
    update({
      ...value,
      favorites: [
        ...value.favorites,
        { id: makeId("fav"), label: name, path: normalized, groupId: UNGROUPED_ID, kind: "custom" },
      ],
    });
  }

  function removeFavorite(id: string) {
    const target = value.favorites.find((item) => item.id === id);
    if (!target || id === ROOT_FAVORITE_ID) return;
    const removedDefaults =
      target.kind === "default"
        ? Array.from(new Set([...(value.removedDefaults || []), id]))
        : value.removedDefaults || [];
    update({
      ...value,
      favorites: value.favorites.filter((item) => item.id !== id),
      removedDefaults,
    });
  }

  function renameFavorite(id: string, label: string) {
    const name = normalizeName(label);
    if (!name) return;
    update({
      ...value,
      favorites: value.favorites.map((item) => (item.id === id ? { ...item, label: name } : item)),
    });
  }

  function moveFavorite(id: string, groupId: string) {
    const target =
      groupId === UNGROUPED_ID || value.groups.some((group) => group.id === groupId)
        ? groupId
        : UNGROUPED_ID;
    update({
      ...value,
      favorites: value.favorites.map((item) =>
        item.id === id ? { ...item, groupId: target } : item,
      ),
    });
  }

  function addGroup(name: string) {
    const clean = normalizeName(name);
    const existing = readServerRecord(serverId)?.groups ?? value.groups;
    if (!clean || existing.some((group) => group.name.toLowerCase() === clean.toLowerCase())) {
      return false;
    }
    update({
      ...value,
      groups: [...value.groups, { id: makeId("grp"), name: clean }],
    });
    return true;
  }

  function renameGroup(id: string, name: string) {
    const clean = normalizeName(name);
    if (
      !clean ||
      value.groups.some(
        (group) => group.id !== id && group.name.toLowerCase() === clean.toLowerCase(),
      )
    ) {
      return false;
    }
    update({
      ...value,
      groups: value.groups.map((group) => (group.id === id ? { ...group, name: clean } : group)),
    });
    return true;
  }

  function removeGroup(id: string) {
    if (id === UNGROUPED_ID) return;
    update({
      favorites: value.favorites.map((item) =>
        item.groupId === id ? { ...item, groupId: UNGROUPED_ID } : item,
      ),
      groups: value.groups.filter((group) => group.id !== id),
      collapsed: Object.fromEntries(Object.entries(value.collapsed).filter(([key]) => key !== id)),
    });
  }

  function toggleGroup(id: string) {
    update({
      ...value,
      collapsed: { ...value.collapsed, [id]: !value.collapsed[id] },
    });
  }

  return {
    favorites: value.favorites,
    groups: value.groups,
    collapsed: value.collapsed,
    removedDefaults: value.removedDefaults || [],
    addFavorite,
    removeFavorite,
    renameFavorite,
    moveFavorite,
    addGroup,
    renameGroup,
    removeGroup,
    toggleGroup,
  };
}
