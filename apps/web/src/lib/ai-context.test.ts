import { describe, expect, it } from "vitest";
import { selectionContext } from "./ai-context";
import { createWindowId } from "@/src/components/window/window-context";

describe("explicit AI selection context", () => {
  it("rejects empty and oversized UTF-8 selections instead of silently truncating", () => {
    expect(() => selectionContext("terminal-selection", "")).toThrow("Select text");
    expect(() => selectionContext("editor-selection", "🌍".repeat(5000))).toThrow("too large");
  });
  it("does not invent shell, OS or terminal cwd", () => {
    const context = selectionContext("terminal-selection", "error", "s1", "Staging");
    expect(context.os).toBeUndefined();
    expect(context.shell).toBeUndefined();
    expect(context.path).toBeUndefined();
  });
  it("keeps selection handoffs in separate windows", () => {
    expect(createWindowId("ai", { aiRequestId: "one", serverId: "s1" })).not.toBe(
      createWindowId("ai", { aiRequestId: "two", serverId: "s2" }),
    );
  });
});
