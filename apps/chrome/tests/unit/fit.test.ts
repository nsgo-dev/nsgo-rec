import { expect, test } from "bun:test";
import { fitRect } from "../../src/editor/fit";

test("a frame of the export's shape fills it, to within 1 % of rounding", () => {
  expect(fitRect({ width: 1600, height: 712 }, { width: 1600, height: 712 })).toEqual({ x: 0, y: 0, width: 1600, height: 712 });
  // Chrome's capture scaled down under load, or rounded to even.
  expect(fitRect({ width: 1598, height: 712 }, { width: 1600, height: 712 })).toEqual({ x: 0, y: 0, width: 1600, height: 712 });
  expect(fitRect({ width: 1066, height: 474 }, { width: 1600, height: 712 })).toEqual({ x: 0, y: 0, width: 1600, height: 712 });
  // An odd recording made even for H.264, and a GIF at a share of the size.
  expect(fitRect({ width: 1601, height: 713 }, { width: 1600, height: 712 })).toEqual({ x: 0, y: 0, width: 1600, height: 712 });
  expect(fitRect({ width: 3024, height: 1656 }, { width: 1008, height: 552 })).toEqual({ x: 0, y: 0, width: 1008, height: 552 });
});

test("a frame of another shape is fitted inside the export whole and centered, in whole pixels", () => {
  // A wide tab resized to almost square: pillarboxed.
  expect(fitRect({ width: 788, height: 712 }, { width: 1600, height: 712 })).toEqual({ x: 406, y: 0, width: 788, height: 712 });
  // Narrower than the export and larger: scaled down to its height.
  expect(fitRect({ width: 1800, height: 1424 }, { width: 1600, height: 712 })).toEqual({ x: 350, y: 0, width: 900, height: 712 });
  // Wider: letterboxed.
  expect(fitRect({ width: 1000, height: 200 }, { width: 800, height: 600 })).toEqual({ x: 0, y: 220, width: 800, height: 160 });
  for (const [w, h] of [[787, 711], [333, 999], [4000, 100], [999, 1001]]) {
    const r = fitRect({ width: w!, height: h! }, { width: 1600, height: 712 });
    expect(Number.isInteger(r.x) && Number.isInteger(r.y)).toBe(true);
    expect(r.x + r.width).toBeLessThanOrEqual(1600);
    expect(r.y + r.height).toBeLessThanOrEqual(712);
    expect(r.width === 1600 || r.height === 712).toBe(true);
    expect(Math.abs(r.width / r.height / (w! / h!) - 1)).toBeLessThan(0.02);
  }
});
