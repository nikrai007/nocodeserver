import { describe, expect, it } from "vitest";

import { preserveViewportX } from "./MaterialWebDesktop";

describe("preserveViewportX", () => {
  it("keeps an open window at the same viewport position when the rail changes width", () => {
    expect(preserveViewportX(64, 264, 86)).toBe(242);
    expect(preserveViewportX(242, 86, 264)).toBe(64);
  });
});
