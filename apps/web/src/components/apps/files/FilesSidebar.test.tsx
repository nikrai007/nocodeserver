import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { FilesSidebar } from "@/src/components/apps/files/FilesSidebar";
import { WindowManagerProvider } from "@/src/components/window/window-context";

const onOpenApplications = vi.fn();

describe("FilesSidebar applications", () => {
  it("shows a single Applications nav item that opens the catalog", async () => {
    const user = userEvent.setup();
    onOpenApplications.mockClear();
    render(
      <WindowManagerProvider>
        <FilesSidebar
          path="/"
          homePath="~"
          servers={[]}
          activeId=""
          onSelectServer={() => {}}
          onOpenFavorite={() => {}}
          onOpenApplications={onOpenApplications}
        />
      </WindowManagerProvider>,
    );

    const button = screen.getByRole("button", { name: "Applications" });
    expect(button).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Editor" })).not.toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "Applications" })).toHaveLength(1);
    await user.click(button);
    expect(onOpenApplications).toHaveBeenCalledTimes(1);
  });
});
