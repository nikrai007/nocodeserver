import { describe, expect, it } from "vitest";
import { contrastRatio, hexToRgb, whiteOver } from "@/src/lib/contrast";
import { ABOUT_INK, ABOUT_STONE_RANGE, ABOUT_SURFACE } from "./about-theme";

/** Every surface the About text can land on. */
const SURFACES = [ABOUT_SURFACE, ...ABOUT_STONE_RANGE].map(hexToRgb);

describe("About text contrast", () => {
  it.each(Object.entries(ABOUT_INK))(
    "%s ink clears WCAG AA (4.5:1) on every surface",
    (_level, alpha) => {
      for (const surface of SURFACES) {
        const text = whiteOver(
          `#${surface.map((c) => c.toString(16).padStart(2, "0")).join("")}`,
          alpha,
        );
        expect(contrastRatio(text, surface)).toBeGreaterThanOrEqual(4.5);
      }
    },
  );

  it("keeps a clear hierarchy between title, body, and muted ink", () => {
    expect(ABOUT_INK.title).toBeGreaterThan(ABOUT_INK.body);
    expect(ABOUT_INK.body).toBeGreaterThan(ABOUT_INK.muted);
    expect(ABOUT_INK.muted).toBeGreaterThan(ABOUT_INK.faint);
  });
});

it("keeps light-mode Info text readable on its light surfaces", async () => {
  const { readFileSync } = await import("node:fs");
  const css = readFileSync("app/globals.css", "utf8");
  const light = css.match(/html\[data-theme="light"\] \.ncs-about\s*\{([^}]+)\}/)?.[1];
  expect(light).toBeDefined();
  for (const level of Object.keys(ABOUT_INK)) {
    const color = light!.match(new RegExp(`--ncs-about-${level}:\\s*(#[0-9a-f]+)`))?.[1];
    expect(color).toBeDefined();
    for (const surface of ["#ffffff", "#f6f6f7", "#e8e8eb"]) {
      expect(contrastRatio(hexToRgb(color!), hexToRgb(surface))).toBeGreaterThanOrEqual(4.5);
    }
  }
});
