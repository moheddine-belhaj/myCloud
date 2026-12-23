import { describe, expect, it } from "vitest";
import { heights, offsets } from "./cube-geometry";

describe("offsets", () => {
  it("centres the stack on the cube's centre", () => {
    const o = offsets(3);
    const top = (o[0] ?? 0) - heights[0] / 2;
    const last = heights.length - 1;
    const bottom = (o[last] ?? 0) + heights[last]! / 2;
    expect(top + bottom).toBeCloseTo(0);
  });

  it("leaves exactly the gap between neighbours", () => {
    const o = offsets(54);
    for (let i = 1; i < heights.length; i++) {
      const gap = (o[i] ?? 0) - heights[i]! / 2 - ((o[i - 1] ?? 0) + heights[i - 1]! / 2);
      expect(gap).toBeCloseTo(54);
    }
  });
});
