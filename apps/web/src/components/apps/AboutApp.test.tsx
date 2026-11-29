import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";

import { AboutApp } from "./AboutApp";
import { APP_ICON } from "./about-theme";

describe("AboutApp", () => {
  it("names the product and the owner", () => {
    render(<AboutApp />);
    expect(screen.getByRole("heading", { name: "NoCode Server" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Porteliq Ventures" })).toBeInTheDocument();
    expect(screen.getByText("Nikhil Kumar · Owner")).toBeInTheDocument();
  });

  it("keeps the owner's whole lockup — frame, portrait, and wordmark", () => {
    render(<AboutApp />);
    const lockup = screen.getByAltText("Porteliq Ventures — Nikhil Kumar");
    expect(lockup).toHaveAttribute("src", "/brand/porteliq-lockup.png");
    // It must sit on its own plate, which is what keeps the frame from being cropped.
    expect(lockup.closest(".ncs-lockup")).not.toBeNull();
    expect(lockup.closest(".ncs-stone")).not.toBeNull();
  });

  it("uses the light app icon in the header, not the dark wordmark art", () => {
    const { container } = render(<AboutApp />);
    const header = container.querySelector("header img");
    expect(header).toHaveAttribute("src", APP_ICON);
    // nocodeserver-mark-v3 is dark ink and vanishes on this surface.
    expect(APP_ICON).not.toContain("mark-v3");
  });

  it("never paints text with an unmeasured white-alpha utility", () => {
    const { container } = render(<AboutApp />);
    const lowContrast = Array.from(container.querySelectorAll("[class*='text-white/']"));
    expect(lowContrast.map((node) => node.className)).toEqual([]);
  });

  it("links out to the site, source, and socials", () => {
    render(<AboutApp />);
    expect(screen.getByRole("link", { name: /nocodeserver.porteliq.com/i })).toHaveAttribute(
      "href",
      "https://nocodeserver.porteliq.com",
    );
    expect(screen.getByRole("link", { name: "View source" })).toHaveAttribute(
      "href",
      "https://github.com/nikrai007/nocodeserver",
    );
    for (const label of ["GitHub", "LinkedIn", "Email"]) {
      expect(screen.getByRole("link", { name: label })).toBeInTheDocument();
    }
  });

  it("lists the product highlights", () => {
    render(<AboutApp />);
    for (const title of ["Open Source", "Simple", "Cross-Server", "Your Infrastructure"]) {
      expect(screen.getByText(title)).toBeInTheDocument();
    }
  });
});
