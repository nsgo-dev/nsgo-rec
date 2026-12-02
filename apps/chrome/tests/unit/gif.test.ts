import { expect, test } from "bun:test";
import { GIFEncoder } from "gifenc";
import { TRANSPARENT, delta } from "../../spike/ext/gif";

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
