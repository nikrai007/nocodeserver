import { describe, it, expect } from "vitest";
import { parseWidget, exampleWidget } from "./widget-spec";
import { browserURL } from "./browser-url";
describe("safe widget schema", () => {
  it("accepts the template and treats HTML as text", () => {
    expect(parseWidget(JSON.stringify(exampleWidget))).toEqual(exampleWidget);
    expect(
      parseWidget(
        JSON.stringify({
          ...exampleWidget,
          blocks: [{ type: "text", label: "Text", text: "<script>alert(1)</script>" }],
        }),
      ).blocks[0].text,
    ).toContain("<script>");
  });
  it.each([
    { type: "script", label: "bad", text: "alert(1)" },
    { type: "link", label: "bad", url: "javascript:alert(1)" },
    { type: "link", label: "bad", url: "https://user:password@example.com" },
    { type: "text", label: "bad", text: "hello", onClick: "run" },
  ])("rejects executable or unknown fields", (block) => {
    expect(() => parseWidget(JSON.stringify({ ...exampleWidget, blocks: [block] }))).toThrow();
  });
  it("bounds UTF-8 content and block counts", () => {
    expect(() =>
      parseWidget(JSON.stringify({ ...exampleWidget, name: "🌍".repeat(25) })),
    ).toThrow();
    expect(() =>
      parseWidget(
        JSON.stringify({ ...exampleWidget, blocks: Array(17).fill(exampleWidget.blocks[0]) }),
      ),
    ).toThrow();
  });
});
describe("browser URL policy", () => {
  it("normalizes public addresses", () =>
    expect(browserURL("example.com/docs")).toBe("https://example.com/docs"));
  it.each([
    "javascript:alert(1)",
    "file:///etc/passwd",
    "data:text/html,test",
    "https://name:secret@example.com",
    "http://localhost:3100",
    "http://127.1:8181",
    "http://[::1]:3100",
  ])("rejects unsafe or local embeds %s", (url) => expect(() => browserURL(url)).toThrow());
  it("rejects the NCS origin", () =>
    expect(() =>
      browserURL("https://ncs.example.com/settings", "https://ncs.example.com"),
    ).toThrow());
});
