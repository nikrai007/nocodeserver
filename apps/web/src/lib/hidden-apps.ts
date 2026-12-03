"use client";

import { preferenceStorage, onPreferenceOwnerReset } from "@/src/lib/preference-storage";
import { hostedAuthEnabled } from "@/src/lib/hosted-auth";
import { CATALOG_APP_IDS } from "@/src/data/apps";

import { useCallback, useMemo, useSyncExternalStore } from "react";

/**
 * Apps are only hidden, never deleted: per account when hosted, per connection locally.
 * Which apps exist is decided in code; this store only records what a connection hides.
 */
const KEY_PREFIX = "nocodeserver-hidden-apps:";
const EVENT = "nocodeserver-hidden-apps";
function storageKey(scope: string) { return hostedAuthEnabled() ? "nocodeserver-hidden-apps" : KEY_PREFIX + scope; }

export function parseHostedHiddenApps(value: unknown): string[] {
  if (!Array.isArray(value) || value.length > CATALOG_APP_IDS.length || value.some(id => typeof id !== "string" || !(CATALOG_APP_IDS as readonly string[]).includes(id)) || new Set(value).size !== value.length) throw new Error("Invalid app visibility preferences");
  return value;
}

let cacheScope = "";
let cacheRaw: string | null = null;
let cacheIds: string[] = [];
onPreferenceOwnerReset(() => { cacheScope = ""; cacheRaw = null; cacheIds = []; });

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
    raw = preferenceStorage.getItem(storageKey(scope));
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
      cacheIds = hostedAuthEnabled() ? parseHostedHiddenApps(parsed) : parsed.filter((id): id is string => typeof id === "string");
    }
  } catch {
    cacheIds = [];
  }
  return cacheIds;
}

function write(scope: string, ids: string[]) {
  if (hostedAuthEnabled()) parseHostedHiddenApps(ids);
  try {
    if (hostedAuthEnabled()) preferenceStorage.setItem(storageKey(scope), JSON.stringify(parseHostedHiddenApps(ids)));
    else if (ids.length === 0) preferenceStorage.removeItem(storageKey(scope));
    else preferenceStorage.setItem(storageKey(scope), JSON.stringify(ids));
  } catch {
    // Private-mode storage failures still update the in-memory view below.
  }
  // Keep the cache authoritative: a null raw means "nothing stored", and leaving the old
  // ids here made a restore look like a no-op.
  cacheScope = scope;
  cacheRaw = ids.length === 0 && !hostedAuthEnabled() ? null : JSON.stringify(ids);
  cacheIds = [...ids];
  emit();
}

export function useHiddenApps(scope: string) {
  const key = hostedAuthEnabled() ? "account" : scope || "local";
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
