"use client";

import { preferenceStorage } from "@/src/lib/preference-storage";

import { useMemo, useSyncExternalStore } from "react";

export const HANDLER_STORAGE_KEY = "nocodeserver-files-handlers";
const EVENT = "nocodeserver-files-handlers";

export type HandlerAppId = "editor" | "viewer";

export const HANDLER_APPS: readonly HandlerAppId[] = ["editor", "viewer"];

export type ServerHandlers = Record<string, HandlerAppId>;

export type HandlerStore = Record<string, ServerHandlers>;

const KEY_RE = /^(ext|name):[\w.+-]{1,64}$/;
const UNSAFE_IDS = new Set(["__proto__", "constructor", "prototype"]);

function isHandlerApp(value: unknown): value is HandlerAppId {
  return typeof value === "string" && (HANDLER_APPS as readonly string[]).includes(value);
}

export function handlerKey(name: string): string {
  const base = (name.split("/").pop() || name).toLowerCase();
  const dot = base.lastIndexOf(".");
  const ext = dot > 0 && dot < base.length - 1 ? base.slice(dot + 1) : "";
  const key = ext ? `ext:${ext}` : base ? `name:${base}` : "";
  return KEY_RE.test(key) ? key : "";
}

export function handlerLabel(name: string): string {
  const key = handlerKey(name);
  if (!key) return "this file type";
  if (key.startsWith("ext:")) return `.${key.slice(4)}`;
  return `“${name.split("/").pop() || name}”`;
}

export function parseHandlerStore(raw: string): HandlerStore {
  const store: HandlerStore = {};
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return store;
    const handlers = (parsed as { defaultHandlers?: unknown }).defaultHandlers;
    if (!handlers || typeof handlers !== "object" || Array.isArray(handlers)) return store;
    for (const [serverId, value] of Object.entries(handlers as Record<string, unknown>)) {
      if (!serverId || serverId.length > 240 || UNSAFE_IDS.has(serverId)) continue;
      if (!value || typeof value !== "object" || Array.isArray(value)) continue;
      const server: ServerHandlers = {};
      for (const [key, app] of Object.entries(value as Record<string, unknown>)) {
        if (!KEY_RE.test(key) || !isHandlerApp(app)) continue;
        server[key] = app;
      }
      if (Object.keys(server).length > 0) store[serverId] = server;
    }
  } catch {
    return store;
  }
  return store;
}

export function readHandlerStore(): HandlerStore {
  try {
    return parseHandlerStore(preferenceStorage.getItem(HANDLER_STORAGE_KEY) || "{}");
  } catch {
    return {};
  }
}

function commit(store: HandlerStore): boolean {
  try {
    preferenceStorage.setItem(HANDLER_STORAGE_KEY, JSON.stringify({ defaultHandlers: store }));
  } catch {
    return false;
  }
  if (typeof window !== "undefined") window.dispatchEvent(new Event(EVENT));
  return true;
}

export function getDefaultHandler(
  serverId: string,
  name: string,
  store: HandlerStore = readHandlerStore(),
): HandlerAppId | null {
  const key = handlerKey(name);
  if (!serverId || !key) return null;
  return store[serverId]?.[key] ?? null;
}

export function setDefaultHandler(serverId: string, name: string, app: HandlerAppId): boolean {
  const key = handlerKey(name);
  if (!serverId || UNSAFE_IDS.has(serverId) || !key) return false;
  const store = readHandlerStore();
  store[serverId] = { ...store[serverId], [key]: app };
  return commit(store);
}

export function clearDefaultHandler(serverId: string, name: string): boolean {
  const key = handlerKey(name);
  const store = readHandlerStore();
  const server = store[serverId];
  if (!key || !server || !(key in server)) return false;
  delete server[key];
  if (Object.keys(server).length === 0) delete store[serverId];
  return commit(store);
}

function subscribe(onStoreChange: () => void) {
  if (typeof window === "undefined") return () => {};
  window.addEventListener(EVENT, onStoreChange);
  window.addEventListener("storage", onStoreChange);
  return () => {
    window.removeEventListener(EVENT, onStoreChange);
    window.removeEventListener("storage", onStoreChange);
  };
}

function readSnapshot() {
  return JSON.stringify({ defaultHandlers: readHandlerStore() });
}

export function useFileHandlers(serverId: string) {
  const raw = useSyncExternalStore(subscribe, readSnapshot, () => "{}");
  const handlers = useMemo<ServerHandlers>(() => {
    const parsed = parseHandlerStore(raw);
    return serverId ? parsed[serverId] || {} : {};
  }, [raw, serverId]);

  return {
    handlers,
    defaultHandlerFor: (name: string): HandlerAppId | null => handlers[handlerKey(name)] ?? null,
    setDefault: (name: string, app: HandlerAppId) => setDefaultHandler(serverId, name, app),
    clearDefault: (name: string) => clearDefaultHandler(serverId, name),
  };
}
