// The GIF export's pure parts: the delta frames over the previous one, the frame delays, the frames missing from the recording, and the size and frame count the editor estimates from.
import { expect, test } from "bun:test";
import { GIFEncoder } from "gifenc";
import { TRANSPARENT, delta, frameDelay, gifWriter } from "../../src/editor/gif";
import { estimateGif, GIF_WARN_BYTES, gifSize, gifTimes } from "../../src/editor/estimate";

test("delta keeps changed pixels and makes the rest transparent", () => {
  const prev = Uint8Array.from([1, 2, 3, 4]);
  expect([...delta(Uint8Array.from([1, 9, 3, 0]), prev)]).toEqual([TRANSPARENT, 9, TRANSPARENT, 0]);
});

test("an unchanged frame compresses to a few bytes with gifenc", () => {
  const w = 640;
  const h = 360;
  const frame = new Uint8Array(w * h).map((_, i) => i % 200);
  const palette = Array.from({ length: 256 }, (_, i) => [i, i, i]);
  const first = GIFEncoder();
  first.writeFrame(frame, w, h, { palette });
  const firstBytes = first.bytes().length;
  const enc = GIFEncoder();
  enc.writeFrame(frame, w, h, { palette });
  enc.writeFrame(delta(frame, frame), w, h, { transparent: true, transparentIndex: TRANSPARENT, dispose: 1 });
  enc.finish();
  const second = enc.bytes().length - firstBytes - 1;
  expect(second).toBeLessThan(2000);
});

test("frame delays add up to the clip's length in whole centiseconds", () => {
  for (const [fps, seconds] of [[15, 15], [24, 15], [10, 7]] as const) {
    const delays = Array.from({ length: fps * seconds }, (_, i) => frameDelay(i, fps));
    expect(delays.every((d) => d % 10 === 0)).toBe(true);
    expect(delays.reduce((a, b) => a + b, 0)).toBe(seconds * 1000);
  }
});

// The frames' delays in milliseconds, read from each frame's graphic control extension (0x21 0xF9 0x04).
function gifDelays(gif: Uint8Array): number[] {
  const out: number[] = [];
  for (let i = 0; i + 5 < gif.length; i++) if (gif[i] === 0x21 && gif[i + 1] === 0xf9 && gif[i + 2] === 0x04) out.push((gif[i + 4]! | (gif[i + 5]! << 8)) * 10);
  return out;
}

test("a timestamp without a frame adds its time to the frame before, so the GIF keeps the range's length", () => {
  const palette = [[0, 0, 0], [255, 255, 255]];
  const frame = (v: number) => new Uint8Array(4).fill(v);
  const w = gifWriter(2, 2, palette, 15);
  for (const f of [null, frame(0), frame(1), null, null, frame(0)]) w.add(f);
  const { gif, frames } = w.finish();
  expect(frames).toBe(3);
  const delays = gifDelays(gif);
  expect(delays).toHaveLength(3);
  // 6 slots at 15 fps are 400 ms; the first frame takes the missing one before it, the second the two after it.
  expect(delays.reduce((a, b) => a + b, 0)).toBe(400);
  expect(delays).toEqual([frameDelay(0, 15) + frameDelay(1, 15), frameDelay(2, 15) + frameDelay(3, 15) + frameDelay(4, 15), frameDelay(5, 15)]);
  expect(String.fromCharCode(...gif.subarray(0, 6))).toBe("GIF89a");
});

test("a GIF's size is the recording's at the chosen percent, in even pixels", () => {
  expect(gifSize(1280, 720, 50)).toEqual({ width: 640, height: 360 });
  expect(gifSize(481, 321, 100)).toEqual({ width: 482, height: 322 });
  expect(gifSize(1366, 768, 25)).toEqual({ width: 342, height: 192 });
  expect(gifSize(3, 3, 25)).toEqual({ width: 2, height: 2 });
});

test("a GIF has one frame per 1/fps of the range", () => {
  expect(gifTimes(0, 1, 10)).toHaveLength(10);
  expect(gifTimes(0.5, 2.5, 15)).toHaveLength(30);
  expect(gifTimes(0, 2.95, 24)).toHaveLength(71);
  expect(gifTimes(1, 1, 15)).toHaveLength(0);
  expect(gifTimes(0.5, 2.5, 15)[0]).toBe(0.5);
});

test("the GIF estimate grows with pixels and frames, and warns at the defaults only for long recordings", () => {
  expect(estimateGif(640, 360, 0)).toBe(0);
  // The spike's 15 s at 640×360, 15 fps, measured 0.6–0.9 MB; the estimate allows for more motion than its clip had.
  const spike = estimateGif(640, 360, 225);
  expect(spike).toBeGreaterThan(0.6e6);
  expect(spike).toBeLessThan(2e6);
  expect(estimateGif(1280, 720, 225)).toBeGreaterThan(spike);
  // 1080p at the defaults (50 %, 15 fps): a minute is far from the warning, an hour far past it.
  const { width, height } = gifSize(1920, 1080, 50);
  expect(estimateGif(width, height, 15 * 60)).toBeLessThan(GIF_WARN_BYTES);
  expect(estimateGif(width, height, 15 * 3600)).toBeGreaterThan(GIF_WARN_BYTES);
});
