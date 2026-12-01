import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { WallpaperProvider } from "@/src/lib/wallpaper";
import { SettingsApp } from "./SettingsApp";

describe("SettingsApp", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    delete document.documentElement.dataset.theme;
    localStorage.removeItem("nocodeserver-appearance");
    localStorage.removeItem("nocodeserver-shell");
    localStorage.removeItem("nocodeserver-wallpaper");
    localStorage.removeItem("nocodeserver-wallpaper-light");
  });

  it("opens the AI section directly and keeps General navigation available", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        Response.json({ configured: false, revision: "", endpoint: "", model: "" }),
      ),
    );
    render(
      <WallpaperProvider>
        <SettingsApp initialSection="ai" />
      </WallpaperProvider>,
    );
    expect(screen.getByRole("button", { name: /^AI$/ })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("heading", { name: "AI settings" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Wallpaper" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "General" }));
    expect(screen.getByRole("heading", { name: "Wallpaper" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: /^AI$/ }));
    expect(screen.getByLabelText("API key")).toHaveValue("");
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
    expect(within(group).getByRole("radio", { name: "Material Web" })).toBeInTheDocument();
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

  it("offers shared glass intensity and tone controls in NCS OS", async () => {
    render(
      <WallpaperProvider>
        <SettingsApp />
      </WallpaperProvider>,
    );

    await userEvent.click(
      within(screen.getByRole("radiogroup", { name: "Surface mode" })).getByRole("radio", {
        name: "Glass",
      }),
    );
    expect(screen.getByRole("slider", { name: "Glass intensity" })).toBeInTheDocument();
    const tones = screen.getByRole("radiogroup", { name: "Glass tone" });
    await userEvent.click(within(tones).getByRole("radio", { name: "Black" }));
    expect(within(tones).getByRole("radio", { name: "Black" })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(JSON.parse(localStorage.getItem("nocodeserver-shell") || "{}")).toMatchObject({
      surfaceMode: "glass",
      glassTone: "black",
    });
  });
});
