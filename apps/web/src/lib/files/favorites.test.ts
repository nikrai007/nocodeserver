import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import {
  DEFAULT_FAVORITES,
  normalizeFavoritePath,
  parseStore,
  ROOT_FAVORITE_ID,
  useServerFavorites,
} from "@/src/lib/files/favorites";

const KEY = "nocodeserver-files-favorites";

describe("files favorites store", () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it("normalizes paths safely", () => {
    expect(normalizeFavoritePath("//srv//logs/")).toBe("/srv/logs");
    expect(normalizeFavoritePath("///")).toBe("/");
  });

  it("ignores malformed persisted entries", () => {
    const parsed = parseStore(
      JSON.stringify({
        "srv-1": {
          favorites: [
            { id: "ok", label: "logs", path: "/var/log", groupId: "bad" },
            { id: "bad", label: "secret", path: "relative" },
            null,
          ],
          groups: [
            { id: "ops", name: "Ops" },
            { id: "ops", name: "Duplicate" },
            { id: "ungrouped", name: "Reserved" },
          ],
          collapsed: { ops: true, broken: "yes" },
        },
      }),
    );
    expect(parsed["srv-1"].favorites).toEqual([
      { id: "ok", label: "logs", path: "/var/log", groupId: "ungrouped", kind: "custom" },
    ]);
    expect(parsed["srv-1"].groups).toEqual([{ id: "ops", name: "Ops" }]);
    expect(parsed["srv-1"].collapsed).toEqual({ ops: true });
  });

  it("seeds one Favorites list with the fixed root plus removable defaults", () => {
    const { result } = renderHook(() => useServerFavorites("srv-1"));
    expect(result.current.favorites.map((item) => item.label)).toEqual([
      "Server Files (/)",
      "Home",
      "tmp",
      "etc",
      "var",
      "Logs",
    ]);
    expect(result.current.favorites[0].id).toBe(ROOT_FAVORITE_ID);
    expect(result.current.favorites.every((item) => item.kind === "default")).toBe(true);
    expect(result.current.favorites[0].path).toBe("/");
    expect(result.current.favorites[1].path).toBe("~");
  });

  it("adds, dedupes, renames, and removes custom favorites", () => {
    const { result } = renderHook(() => useServerFavorites("srv-1"));
    act(() => result.current.addFavorite("/srv/logs/", "Logs"));
    act(() => result.current.addFavorite("/srv/logs", "Duplicate"));
    const added = result.current.favorites.filter((item) => item.kind === "custom");
    expect(added).toHaveLength(1);
    expect(added[0]).toMatchObject({ label: "Logs", path: "/srv/logs" });

    act(() => result.current.renameFavorite(added[0].id, "Remote logs"));
    expect(result.current.favorites.find((item) => item.id === added[0].id)?.label).toBe(
      "Remote logs",
    );

    act(() => result.current.removeFavorite(added[0].id));
    expect(result.current.favorites.filter((item) => item.kind === "custom")).toHaveLength(0);
    expect(result.current.favorites).toHaveLength(DEFAULT_FAVORITES.length);
  });

  it("removes defaults only until they are re-added, and never removes the root", () => {
    const { result } = renderHook(() => useServerFavorites("srv-1"));
    act(() => result.current.removeFavorite("default-tmp"));
    expect(result.current.favorites.some((item) => item.id === "default-tmp")).toBe(false);
    expect(result.current.removedDefaults).toEqual(["default-tmp"]);

    act(() => result.current.removeFavorite(ROOT_FAVORITE_ID));
    expect(result.current.favorites.some((item) => item.id === ROOT_FAVORITE_ID)).toBe(true);

    // A reload keeps the removal.
    const again = renderHook(() => useServerFavorites("srv-1"));
    expect(again.result.current.favorites.some((item) => item.id === "default-tmp")).toBe(false);

    // Adding the same path again brings the shortcut back as a custom entry.
    act(() => again.result.current.addFavorite("/tmp", "Scratch"));
    expect(again.result.current.favorites.some((item) => item.path === "/tmp")).toBe(true);
  });

  it("keeps a renamed default renamed across reloads", () => {
    const { result } = renderHook(() => useServerFavorites("srv-1"));
    act(() => result.current.renameFavorite("default-logs", "Server logs"));
    const again = renderHook(() => useServerFavorites("srv-1"));
    const logs = again.result.current.favorites.filter((item) => item.id === "default-logs");
    expect(logs).toHaveLength(1);
    expect(logs[0].label).toBe("Server logs");
  });

  it("persists per server and survives a remount", () => {
    const first = renderHook(() => useServerFavorites("srv-1"));
    act(() => first.result.current.addFavorite("/srv/logs", "Logs"));
    first.unmount();

    const other = renderHook(() => useServerFavorites("srv-2"));
    expect(other.result.current.favorites).toHaveLength(DEFAULT_FAVORITES.length);
    expect(other.result.current.favorites.some((item) => item.path === "/srv/logs")).toBe(false);

    const again = renderHook(() => useServerFavorites("srv-1"));
    expect(again.result.current.favorites).toContainEqual(
      expect.objectContaining({ label: "Logs", path: "/srv/logs" }),
    );
  });

  it("creates, renames, moves into, and deletes groups without losing favorites", () => {
    const { result } = renderHook(() => useServerFavorites("srv-1"));
    act(() => result.current.addFavorite("/srv/logs", "Logs"));
    act(() => {
      expect(result.current.addGroup("Ops")).toBe(true);
      expect(result.current.addGroup(" ops ")).toBe(false);
    });
    const groupId = result.current.groups[0].id;
    const customId = result.current.favorites.find((item) => item.path === "/srv/logs")!.id;

    act(() => result.current.moveFavorite(customId, groupId));
    expect(result.current.favorites.find((item) => item.id === customId)?.groupId).toBe(groupId);

    // Defaults can be moved into groups too.
    act(() => result.current.moveFavorite("default-tmp", groupId));
    expect(result.current.favorites.find((item) => item.id === "default-tmp")?.groupId).toBe(
      groupId,
    );

    act(() => {
      expect(result.current.renameGroup(groupId, "Infra")).toBe(true);
      expect(result.current.renameGroup(groupId, "Ops")).toBe(true);
    });
    expect(result.current.groups[0].name).toBe("Ops");

    act(() => result.current.toggleGroup(groupId));
    expect(result.current.collapsed[groupId]).toBe(true);

    act(() => result.current.removeGroup(groupId));
    expect(result.current.groups).toHaveLength(0);
    expect(result.current.favorites.find((item) => item.id === customId)?.groupId).toBe(
      "ungrouped",
    );
    expect(result.current.favorites.find((item) => item.id === "default-tmp")?.groupId).toBe(
      "ungrouped",
    );
  });

  it("keeps browser storage free of credentials and file contents", () => {
    const { result } = renderHook(() => useServerFavorites("srv-1"));
    act(() => result.current.addFavorite("/var/log", "Logs"));
    expect(String(localStorage.getItem(KEY))).not.toMatch(/password|secret|contents/i);
  });
});
