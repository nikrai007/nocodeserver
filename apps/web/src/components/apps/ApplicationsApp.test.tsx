import { beforeEach, describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApplicationsApp } from "@/src/components/apps/ApplicationsApp";
import { WindowManagerProvider, useWindowManager } from "@/src/components/window/window-context";

function renderCatalog() {
  return render(
    <WindowManagerProvider>
      <ApplicationsApp />
    </WindowManagerProvider>,
  );
}

function OpenedTitles() {
  const { windows } = useWindowManager();
  return <p data-testid="open-windows">{windows.map((item) => item.app).join(",")}</p>;
}

describe("ApplicationsApp", () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it("shows every catalog app as an icon tile with its name underneath", () => {
    renderCatalog();
    const grid = screen.getByRole("list", { name: "Application list" });
    for (const title of [
      "Servers",
      "System Monitor",
      "Files",
      "Terminal",
      "Editor",
      "Settings",
      "Browser",
      "App Studio",
    ]) {
      expect(within(grid).getByRole("button", { name: title })).toBeInTheDocument();
    }
    expect(within(grid).getAllByRole("listitem")).toHaveLength(10);
    expect(screen.getByText("10 apps")).toBeInTheDocument();
    // The catalogue doesn't list itself.
    expect(within(grid).queryByRole("button", { name: "Apps" })).toBeNull();
  });

  it("puts a visible app mark on each tile, not a bare 18px glyph", () => {
    renderCatalog();
    const tile = screen.getByRole("button", { name: "Editor" });
    const mark = tile.querySelector("[aria-hidden='true']") as HTMLElement;
    expect(mark).toBeTruthy();
    expect(mark.style.width).not.toBe("18px");
  });

  it("marks apps that are not implemented yet", () => {
    renderCatalog();
    expect(screen.getByRole("button", { name: "Port Manager" })).toBeInTheDocument();
    expect(within(screen.getByRole("button", { name: "Editor" })).queryByText("Soon")).toBeNull();
  });

  it("filters the grid by name and can clear the filter", async () => {
    const user = userEvent.setup();
    renderCatalog();
    await user.type(screen.getByLabelText("Search apps"), "edit");
    expect(screen.getByRole("button", { name: "Editor" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Files" })).toBeNull();
    expect(screen.getByText("1 app")).toBeInTheDocument();

    await user.clear(screen.getByLabelText("Search apps"));
    expect(screen.getByRole("button", { name: "Files" })).toBeInTheDocument();
  });

  it("says so when nothing matches", async () => {
    const user = userEvent.setup();
    renderCatalog();
    await user.type(screen.getByLabelText("Search apps"), "zzz");
    expect(screen.getByText("No apps match that name.")).toBeInTheDocument();
  });

  it("launches the app that was clicked", async () => {
    const user = userEvent.setup();
    render(
      <WindowManagerProvider>
        <ApplicationsApp />
        <OpenedTitles />
      </WindowManagerProvider>,
    );
    await user.click(screen.getByRole("button", { name: "Files" }));
    expect(screen.getByTestId("open-windows")).toHaveTextContent("files");
  });

  it("hides an app for this connection without deleting it", async () => {
    const user = userEvent.setup();
    renderCatalog();
    await user.pointer({
      keys: "[MouseRight]",
      target: screen.getByRole("button", { name: "Port Manager" }),
    });
    await user.click(screen.getByRole("menuitem", { name: "Hide for this connection" }));

    expect(screen.queryByRole("button", { name: "Port Manager" })).toBeNull();
    expect(screen.getByRole("status")).toHaveTextContent("Port Manager hidden for this connection");
    expect(screen.getByText("1 hidden on this connection")).toBeInTheDocument();
  });

  it("restores hidden apps in one click", async () => {
    const user = userEvent.setup();
    renderCatalog();
    await user.pointer({
      keys: "[MouseRight]",
      target: screen.getByRole("button", { name: "Databases" }),
    });
    await user.click(screen.getByRole("menuitem", { name: "Hide for this connection" }));
    await user.click(screen.getByRole("button", { name: "Restore all" }));
    expect(screen.getByRole("button", { name: "Databases" })).toBeInTheDocument();
  });

  it("opens an app from its context menu", async () => {
    const user = userEvent.setup();
    render(
      <WindowManagerProvider>
        <ApplicationsApp />
        <OpenedTitles />
      </WindowManagerProvider>,
    );
    await user.pointer({
      keys: "[MouseRight]",
      target: screen.getByRole("button", { name: "Settings" }),
    });
    await user.click(screen.getByRole("menuitem", { name: "Open" }));
    expect(screen.getByTestId("open-windows")).toHaveTextContent("settings");
  });
});
