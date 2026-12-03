import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  WindowManagerProvider,
  createWindowId,
  useWindowManager,
} from "@/src/components/window/window-context";

afterEach(() => vi.unstubAllGlobals());

it("fits open and resized windows to narrow viewports and keeps maximize restore geometry", () => {
  let manager!: ReturnType<typeof useWindowManager>;
  function Harness() { manager = useWindowManager(); return null; }
  vi.stubGlobal("innerWidth", 1280); vi.stubGlobal("innerHeight", 900);
  render(<WindowManagerProvider><Harness /></WindowManagerProvider>);
  act(() => manager.openWindow("settings"));
  const original = { ...manager.windows[0] };
  act(() => manager.maximizeWindow(original.id));
  vi.stubGlobal("innerWidth", 390);
  act(() => window.dispatchEvent(new Event("resize")));
  expect(manager.windows[0].width).toBe(390);
  expect(manager.windows[0].restoreBounds).toMatchObject({ width: original.width, x: original.x });
  vi.stubGlobal("innerWidth", 1280);
  act(() => window.dispatchEvent(new Event("resize")));
  act(() => manager.restoreWindow(original.id));
  expect(manager.windows[0]).toMatchObject({ width: original.width, height: original.height, x: original.x, y: original.y });
  vi.stubGlobal("innerWidth", 390);
  act(() => window.dispatchEvent(new Event("resize")));
  let win = manager.windows[0];
  expect(win.x).toBeGreaterThanOrEqual(0);
  expect(win.x + win.width).toBeLessThanOrEqual(390);
  act(() => manager.updateWindowPosition(win.id, 900, 900));
  win = manager.windows[0];
  expect(win.x + win.width).toBeLessThanOrEqual(390);
  expect(win.y + win.height).toBeLessThanOrEqual(760);
  vi.stubGlobal("innerWidth", 280); vi.stubGlobal("innerHeight", 300);
  act(() => window.dispatchEvent(new Event("resize")));
  act(() => manager.updateWindowSize(win.id, 800, 800, 100, 100));
  win = manager.windows[0];
  expect(win.x + win.width).toBeLessThanOrEqual(280);
  expect(win.y + win.height).toBeLessThanOrEqual(160);
  act(() => manager.openWindow("files", { serverId: "phone" }));
  expect(manager.windows[1].x + manager.windows[1].width).toBeLessThanOrEqual(280);
});

it("preserves desktop dragging while fitting a maximized window restored on mobile", () => {
  let manager!: ReturnType<typeof useWindowManager>;
  function Harness() { manager = useWindowManager(); return null; }
  vi.stubGlobal("innerWidth", 1280); vi.stubGlobal("innerHeight", 900);
  render(<WindowManagerProvider><Harness /></WindowManagerProvider>);
  act(() => manager.openWindow("settings"));
  const id = manager.windows[0].id;
  act(() => manager.updateWindowPosition(id, 1000, 200));
  expect(manager.windows[0].x).toBe(1000);
  act(() => manager.maximizeWindow(id));
  vi.stubGlobal("innerWidth", 390);
  act(() => window.dispatchEvent(new Event("resize")));
  act(() => manager.restoreWindow(id));
  expect(manager.windows[0].maximized).toBe(false);
  expect(manager.windows[0].x + manager.windows[0].width).toBeLessThanOrEqual(390);
});

it("opens windows maximized on narrow viewports so app chrome never floats under the dock", () => {
  let manager!: ReturnType<typeof useWindowManager>;
  function Harness() { manager = useWindowManager(); return null; }
  vi.stubGlobal("innerWidth", 402); vi.stubGlobal("innerHeight", 874);
  render(<WindowManagerProvider><Harness /></WindowManagerProvider>);
  act(() => manager.openWindow("servers"));
  const win = manager.windows[0];
  expect(win.maximized).toBe(true);
  expect(win).toMatchObject({ x: 0, y: 0, width: 402, height: 874 - 32 });
  vi.stubGlobal("innerWidth", 1280); vi.stubGlobal("innerHeight", 900);
  act(() => manager.openWindow("settings"));
  expect(manager.windows[1].maximized).toBe(false);
});

describe("server-scoped windows", () => {
  it("gives each server its own files window and keeps terminal tabs in one window", () => {
    expect(createWindowId("files", { serverId: "prod" })).toBe("files:prod");
    expect(createWindowId("files", { serverId: "home" })).toBe("files:home");
    expect(createWindowId("terminal", { serverId: "gpu" })).toBe("terminal");
    expect(createWindowId("terminal", { serverId: "home" })).toBe("terminal");
    expect(createWindowId("editor", { serverId: "prod", filePath: "/etc/hosts" })).not.toBe(
      createWindowId("editor", { serverId: "home", filePath: "/etc/hosts" }),
    );
  });

  it("keeps two file windows when they target different servers", async () => {
    const user = userEvent.setup();

    function Harness() {
      const { windows, openWindow } = useWindowManager();
      return (
        <>
          <button
            type="button"
            onClick={() => openWindow("files", { serverId: "prod", serverName: "Production" })}
          >
            Production
          </button>
          <button
            type="button"
            onClick={() => openWindow("files", { serverId: "home", serverName: "Homelab" })}
          >
            Homelab
          </button>
          <ul>
            {windows.map((item) => (
              <li key={item.id}>
                {item.id}:{item.serverId}
              </li>
            ))}
          </ul>
        </>
      );
    }

    render(
      <WindowManagerProvider>
        <Harness />
      </WindowManagerProvider>,
    );

    await user.click(screen.getByRole("button", { name: "Production" }));
    await user.click(screen.getByRole("button", { name: "Homelab" }));

    expect(screen.getByText("files:prod:prod")).toBeInTheDocument();
    expect(screen.getByText("files:home:home")).toBeInTheDocument();
  });
});
