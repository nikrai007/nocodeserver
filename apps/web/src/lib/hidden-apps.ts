"use client";

import { useCallback, useMemo, useSyncExternalStore } from "react";

/**
 * "Uninstalled" apps are only hidden — for one connection scope (a server), never deleted.
 * Which apps exist is decided in code; this store only records what a connection hides.
 */
const KEY_PREFIX = "nocodeserver-hidden-apps:";
const EVENT = "nocodeserver-hidden-apps";

let cacheScope = "";
let cacheRaw: string | null = null;
let cacheIds: string[] = [];

function emit() {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new Event(EVENT));
}

function subscribe(onChange: () => void) {
  window.addEventListener(EVENT, onChange);
  window.addEventListener("storage", onChange);
  return () => {
    window.removeEventListener(EVENT, onChange);
    window.removeEventListener("storage", onChange);
  };
}

function readHidden(scope: string): string[] {
  let raw: string | null = null;
  try {
    raw = localStorage.getItem(KEY_PREFIX + scope);
  } catch {
    raw = null;
  }
  if (raw === cacheRaw && scope === cacheScope) return cacheIds;
  cacheScope = scope;
  cacheRaw = raw;
  cacheIds = [];
  if (!raw) return cacheIds;
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (Array.isArray(parsed)) {
      cacheIds = parsed.filter((id): id is string => typeof id === "string");
    }
  } catch {
    cacheIds = [];
  }
  return cacheIds;
}

function write(scope: string, ids: string[]) {
  try {
    if (ids.length === 0) localStorage.removeItem(KEY_PREFIX + scope);
    else localStorage.setItem(KEY_PREFIX + scope, JSON.stringify(ids));
  } catch {
    // Private-mode storage failures still update the in-memory view below.
  }
  // Keep the cache authoritative: a null raw means "nothing stored", and leaving the old
  // ids here made a restore look like a no-op.
  cacheScope = scope;
  cacheRaw = ids.length === 0 ? null : JSON.stringify(ids);
  cacheIds = [...ids];
  emit();
}

export function useHiddenApps(scope: string) {
  const key = scope || "local";
  const list = useSyncExternalStore(
    subscribe,
    () => readHidden(key),
    () => [],
  );
  const hidden = useMemo(() => new Set(list), [list]);

  const hide = useCallback(
    (id: string) => {
      const current = readHidden(key);
      if (current.includes(id)) return;
      write(key, [...current, id]);
    },
    [key],
  );

  const show = useCallback(
    (id: string) => {
      const current = readHidden(key);
      if (!current.includes(id)) return;
      write(
        key,
        current.filter((item) => item !== id),
      );
    },
    [key],
  );

  const showAll = useCallback(() => {
    write(key, []);
  }, [key]);

  return useMemo(
    () => ({ hidden, hide, show, showAll, hiddenIds: list }),
    [hidden, hide, show, showAll, list],
  );
}
