import { beforeEach, describe, expect, it } from "vitest";
import {
  HANDLER_STORAGE_KEY,
  clearDefaultHandler,
  getDefaultHandler,
  handlerKey,
  handlerLabel,
  parseHandlerStore,
  setDefaultHandler,
} from "@/src/lib/files/file-handlers";

describe("file handler store", () => {
  beforeEach(() => localStorage.clear());

  it("keys files by extension or by bare name", () => {
    expect(handlerKey("/etc/app.conf")).toBe("ext:conf");
    expect(handlerKey("Archive.TAR.GZ")).toBe("ext:gz");
    expect(handlerKey("Dockerfile")).toBe("name:dockerfile");
    expect(handlerKey(".env")).toBe("name:.env");
    expect(handlerLabel("notes.txt")).toBe(".txt");
    expect(handlerLabel("Dockerfile")).toBe("“Dockerfile”");
  });

  it("persists a per-server, per-type handler with no paths or content", () => {
    expect(setDefaultHandler("srv-1", "/home/notes.txt", "editor")).toBe(true);
    expect(getDefaultHandler("srv-1", "/var/other.txt")).toBe("editor");
    const raw = localStorage.getItem(HANDLER_STORAGE_KEY) || "";
    expect(raw).toBe('{"defaultHandlers":{"srv-1":{"ext:txt":"editor"}}}');
    expect(raw).not.toContain("/home");
  });

  it("isolates servers and extensions", () => {
    setDefaultHandler("srv-1", "a.txt", "editor");
    setDefaultHandler("srv-2", "a.md", "viewer");
    expect(getDefaultHandler("srv-1", "b.txt")).toBe("editor");
    expect(getDefaultHandler("srv-2", "b.txt")).toBeNull();
    expect(getDefaultHandler("srv-2", "b.md")).toBe("viewer");
    expect(getDefaultHandler("srv-3", "b.txt")).toBeNull();
  });

  it("clears one handler without touching the others", () => {
    setDefaultHandler("srv-1", "a.txt", "editor");
    setDefaultHandler("srv-1", "a.md", "editor");
    expect(clearDefaultHandler("srv-1", "b.txt")).toBe(true);
    expect(getDefaultHandler("srv-1", "a.txt")).toBeNull();
    expect(getDefaultHandler("srv-1", "a.md")).toBe("editor");
  });

  it("ignores malformed and hostile persisted JSON", () => {
    expect(parseHandlerStore("{")).toEqual({});
    expect(parseHandlerStore('{"defaultHandlers":[]}')).toEqual({});
    expect(
      parseHandlerStore(
        JSON.stringify({
          defaultHandlers: {
            "srv-1": { "ext:txt": "editor", "ext:exe": "shell", bad: "editor" },
            __proto__: { "ext:js": "editor" },
          },
        }),
      ),
    ).toEqual({ "srv-1": { "ext:txt": "editor" } });
  });
});
