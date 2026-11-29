import { afterEach, describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { WallpaperProvider } from "@/src/lib/wallpaper";
import { SettingsApp } from "./SettingsApp";

describe("SettingsApp", () => {
  afterEach(() => {
    delete document.documentElement.dataset.theme;
    localStorage.removeItem("nocodeserver-appearance");
    localStorage.removeItem("nocodeserver-wallpaper");
    localStorage.removeItem("nocodeserver-wallpaper-light");
  });

  it("shows the General tab with wallpaper selection", async () => {
    render(
      <WallpaperProvider>
        <SettingsApp />
      </WallpaperProvider>,
    );
    expect(screen.getByRole("button", { name: "General" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("heading", { name: "General" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Wallpaper" })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Wallpaper 1" })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Wallpaper 7" })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Upload wallpaper" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Upload wallpaper…" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Dock" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Check for updates/i })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("option", { name: "Wallpaper 4" }));
    expect(screen.getByRole("option", { name: "Wallpaper 4" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  it("offers NCS OS as the desktop theme, not macOS", () => {
    render(
      <WallpaperProvider>
        <SettingsApp />
      </WallpaperProvider>,
    );
    const group = screen.getByRole("radiogroup", { name: "Theme" });
    expect(within(group).getByRole("radio", { name: "NCS OS" })).toBeInTheDocument();
    expect(within(group).queryByRole("radio", { name: "macOS" })).toBeNull();
    expect(within(group).getByRole("radio", { name: "NCS OS" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(screen.getByText(/NCS OS is this desktop/)).toBeInTheDocument();
  });

  it("keeps the supplied wallpaper set in light mode", () => {
    document.documentElement.dataset.theme = "light";
    render(
      <WallpaperProvider>
        <SettingsApp />
      </WallpaperProvider>,
    );
    expect(screen.getByRole("option", { name: "Wallpaper 1" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByRole("option", { name: "Wallpaper 7" })).toBeInTheDocument();
    expect(
      screen.getByRole("option", { name: "Wallpaper 1" }).querySelector("span"),
    ).toHaveAttribute("style", 'background-image: url("/wallpapers/wallpaper-1.png");');
  });
});
