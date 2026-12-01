export type ContextSnapshot = {
  version: 1;
  serverId: string;
  serverLabel: string;
  source: "manual" | "terminal-selection" | "editor-selection";
  capturedAt: string;
  text: string;
  notes: string;
  os?: string;
  shell?: string;
  path?: string;
};

export const MAX_CONTEXT_BYTES = 16_000;
export function contextBytes(value: unknown) {
  return new TextEncoder().encode(JSON.stringify(value)).length;
}
export function selectionContext(
  source: "terminal-selection" | "editor-selection",
  text: string,
  serverId = "",
  serverLabel = "",
  path?: string,
): ContextSnapshot {
  if (!text.trim()) throw new Error("Select text first. Only your selection is shared.");
  const snapshot: ContextSnapshot = {
    version: 1,
    serverId,
    serverLabel,
    source,
    capturedAt: new Date().toISOString(),
    text,
    notes: "",
    ...(path ? { path } : {}),
  };
  if (contextBytes(snapshot) > MAX_CONTEXT_BYTES)
    throw new Error("Selection is too large. Select less than 16 KB of text.");
  return snapshot;
}
