import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FavoritesSection } from "@/src/components/apps/files/FavoritesSection";
import { WindowManagerProvider } from "@/src/components/window/window-context";
import type { Favorite, FavoriteGroup } from "@/src/lib/files/favorites";

const noop = vi.fn();
const favorites: Favorite[] = [
  {
    id: "default-root",
    label: "Server Files (/)",
    path: "/",
    groupId: "ungrouped",
    kind: "default",
  },
  { id: "default-tmp", label: "tmp", path: "/tmp", groupId: "ungrouped", kind: "default" },
  { id: "fav-1", label: "Projects", path: "/srv/projects", groupId: "ungrouped", kind: "custom" },
];
const groups: FavoriteGroup[] = [{ id: "grp-1", name: "Ops" }];

function renderSection({ groups: sectionGroups = [] }: { groups?: FavoriteGroup[] } = {}) {
  const actions = {
    onOpen: noop,
    onAddToFavorites: vi.fn(),
    onNewGroup: vi.fn(() => true),
    onRenameFavorite: vi.fn(),
    onRemoveFavorite: vi.fn(),
    onMoveFavorite: vi.fn(),
    onRenameGroup: vi.fn(() => true),
    onDeleteGroup: vi.fn(),
    onToggleGroup: vi.fn(),
  };
  render(
    <WindowManagerProvider>
      <FavoritesSection
        path="/"
        homePath="/root"
        favorites={favorites}
        groups={sectionGroups}
        collapsed={{}}
        canAdd
        actions={actions}
      />
    </WindowManagerProvider>,
  );
  return actions;
}

beforeEach(() => {
  vi.clearAllMocks();
});
afterEach(() => {
  fireEvent.mouseDown(document.body);
});

describe("FavoritesSection popovers", () => {
  it("opens New Group from the header and closes after submit", async () => {
    const user = userEvent.setup();
    const actions = renderSection();
    await user.click(screen.getByRole("button", { name: "Favorites options" }));
    await user.click(screen.getByRole("menuitem", { name: "New Group" }));
    const input = screen.getByLabelText("Group name");
    await user.type(input, "Infra{Enter}");
    expect(actions.onNewGroup).toHaveBeenCalledWith("Infra");
    expect(screen.queryByLabelText("Group name")).not.toBeInTheDocument();
    expect(screen.queryByRole("menu", { name: "Favorite actions" })).not.toBeInTheDocument();
  });

  it("closes menus and forms on outside click and Escape", async () => {
    const user = userEvent.setup();
    renderSection();
    const favorite = screen.getByRole("button", { name: "Favorite: tmp" });

    fireEvent.contextMenu(favorite, { clientX: 20, clientY: 20 });
    expect(screen.getByRole("menuitem", { name: "Rename" })).toBeInTheDocument();
    // The dismiss listener is attached on the next tick (so the opening click
    // does not close the menu).
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    fireEvent.mouseDown(document.body);
    expect(screen.queryByRole("menuitem", { name: "Rename" })).not.toBeInTheDocument();

    fireEvent.contextMenu(favorite, { clientX: 20, clientY: 20 });
    await user.click(screen.getByRole("menuitem", { name: "Rename" }));
    expect(screen.getByLabelText("Rename favorite")).toBeInTheDocument();
    fireEvent.mouseDown(document.body);
    expect(screen.queryByLabelText("Rename favorite")).not.toBeInTheDocument();

    fireEvent.contextMenu(favorite, { clientX: 20, clientY: 20 });
    await user.click(screen.getByRole("menuitem", { name: "Move to Group" }));
    expect(screen.getByText("Move to Group")).toBeInTheDocument();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByText("Move to Group")).not.toBeInTheDocument();
  });

  it("renames and removes defaults but keeps the fixed root locked", async () => {
    const user = userEvent.setup();
    const actions = renderSection();
    const root = screen.getByRole("button", { name: "Favorite: Server Files (/)" });
    fireEvent.contextMenu(root, { clientX: 20, clientY: 20 });
    expect(screen.queryByRole("menu", { name: "Favorite actions" })).not.toBeInTheDocument();

    fireEvent.contextMenu(screen.getByRole("button", { name: "Favorite: tmp" }), {
      clientX: 20,
      clientY: 20,
    });
    await user.click(screen.getByRole("menuitem", { name: "Rename" }));
    await user.clear(screen.getByLabelText("Rename favorite"));
    await user.type(screen.getByLabelText("Rename favorite"), "Temp{Enter}");
    expect(actions.onRenameFavorite).toHaveBeenCalledWith("default-tmp", "Temp");

    fireEvent.contextMenu(screen.getByRole("button", { name: "Favorite: tmp" }), {
      clientX: 20,
      clientY: 20,
    });
    await user.click(screen.getByRole("menuitem", { name: "Remove from Favorites" }));
    expect(actions.onRemoveFavorite).toHaveBeenCalledWith("default-tmp");
    await waitFor(() =>
      expect(screen.queryByRole("menu", { name: "Favorite actions" })).not.toBeInTheDocument(),
    );
  });

  it("moves a favorite into a group and closes the picker", async () => {
    const user = userEvent.setup();
    const actions = renderSection({ groups });
    fireEvent.contextMenu(screen.getByRole("button", { name: "Favorite: tmp" }), {
      clientX: 20,
      clientY: 20,
    });
    await user.click(screen.getByRole("menuitem", { name: "Move to Group" }));
    await user.click(screen.getByText("Ops", { selector: ".ncs-menu button" }));
    expect(actions.onMoveFavorite).toHaveBeenCalledWith("default-tmp", "grp-1");
    expect(screen.queryByText("Move to Group")).not.toBeInTheDocument();
  });

  it("keeps one Favorites heading and shows the add button in its header", () => {
    renderSection();
    expect(screen.getAllByText("Favorites")).toHaveLength(1);
    expect(
      screen.getByRole("button", { name: "Add current folder to Favorites" }),
    ).toBeInTheDocument();
  });
});
