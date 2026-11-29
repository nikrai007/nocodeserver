import { describe, expect, it } from "vitest";
import { parseAppearance } from "@/src/lib/appearance";

describe("parseAppearance", () => {
  it("defaults to NCS OS when nothing is stored", () => {
    expect(parseAppearance(null)).toBe("ncsos");
    expect(parseAppearance("")).toBe("ncsos");
  });

  it("keeps Aura when the user picked it", () => {
    expect(parseAppearance("aura")).toBe("aura");
  });

  it("migrates the old macos id to NCS OS", () => {
    expect(parseAppearance("macos")).toBe("ncsos");
  });

  it("falls back to NCS OS for unknown ids", () => {
    expect(parseAppearance("windows-98")).toBe("ncsos");
  });
});
