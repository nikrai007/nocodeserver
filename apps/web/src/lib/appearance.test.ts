import { describe, expect, it } from "vitest";
import { parseAppearance, parseShellPrefs } from "@/src/lib/appearance";

describe("parseAppearance", () => {
  it("defaults to NCS OS when nothing is stored", () => {
    expect(parseAppearance(null)).toBe("ncsos");
    expect(parseAppearance("")).toBe("ncsos");
  });

  it("keeps Aura when the user picked it", () => {
    expect(parseAppearance("aura")).toBe("aura");
  });

  it("keeps Material Web and normalises the matweb alias", () => {
    expect(parseAppearance("material-web")).toBe("material-web");
    expect(parseAppearance("matweb")).toBe("material-web");
  });

  it("migrates the old macos id to NCS OS", () => {
    expect(parseAppearance("macos")).toBe("ncsos");
  });

  it("falls back to NCS OS for unknown ids", () => {
    expect(parseAppearance("windows-98")).toBe("ncsos");
  });
});

describe("parseShellPrefs", () => {
  it("defaults to the current (solid) surface", () => {
    expect(parseShellPrefs("").surfaceMode).toBe("solid");
    expect(parseShellPrefs("{}").surfaceMode).toBe("solid");
  });

  it("keeps a stored glass surface", () => {
    expect(parseShellPrefs('{"surfaceMode":"glass"}').surfaceMode).toBe("glass");
  });

  it("defaults glass tone to auto and keeps supported tone choices", () => {
    expect(parseShellPrefs("").glassTone).toBe("auto");
    expect(parseShellPrefs('{"glassTone":"light"}').glassTone).toBe("light");
    expect(parseShellPrefs('{"glassTone":"black"}').glassTone).toBe("black");
    expect(parseShellPrefs('{"glassTone":"purple"}').glassTone).toBe("auto");
  });

  it("rejects unknown surface values", () => {
    expect(parseShellPrefs('{"surfaceMode":"frosted"}').surfaceMode).toBe("solid");
  });

  it("clamps out-of-range sliders and keeps booleans", () => {
    const prefs = parseShellPrefs(
      '{"blur":99,"opacity":10,"radius":2,"compact":true,"clock12":true}',
    );
    expect(prefs.blur).toBe(30);
    expect(prefs.opacity).toBe(60);
    expect(prefs.radius).toBe(6);
    expect(prefs.compact).toBe(true);
    expect(prefs.clock12).toBe(true);
  });

  it("persists the collapsed Material dock preference", () => {
    expect(parseShellPrefs("").materialDockCollapsed).toBe(false);
    expect(parseShellPrefs('{"materialDockCollapsed":true}').materialDockCollapsed).toBe(true);
  });

  it("survives malformed JSON", () => {
    expect(parseShellPrefs("{nope").surfaceMode).toBe("solid");
  });

  it("clamps and defaults glass controls", () => {
    const defaults = parseShellPrefs("");
    expect(defaults.glassIntensity).toBe(72);
    expect(defaults.glassSaturation).toBe(160);
    expect(defaults.glassTint).toBe(14);
    expect(defaults.glassEdge).toBe(62);
    const prefs = parseShellPrefs(
      '{"glassIntensity":200,"glassSaturation":50,"glassTint":-4,"glassEdge":999}',
    );
    expect(prefs.glassIntensity).toBe(100);
    expect(prefs.glassSaturation).toBe(100);
    expect(prefs.glassTint).toBe(0);
    expect(prefs.glassEdge).toBe(100);
  });
});
