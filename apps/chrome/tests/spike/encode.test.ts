// Spike question 5 (#41): which encoders this platform's Chrome offers, whether Mediabunny reads a MediaRecorder WebM (no duration, no cues) and trims it to MP4 and WebM, and what a 15-second GIF costs with gifenc.

import { afterAll, beforeAll, expect, test } from "bun:test";
import { clickAction, launch, save, serveContent, waitFor, type Launched } from "./harness";

let l: Launched;
let content: ReturnType<typeof serveContent>;

beforeAll(async () => {
  content = serveContent();
  l = await launch();
});

afterAll(async () => {
  await l?.close();
  content?.stop();
});

test("encoder matrix", async () => {
  const matrix = await l.probe.evaluate(() => window.spike.encoders());
  await save("encoders", matrix);
  expect((matrix.video as Record<string, { mediabunny: boolean }>).vp9!.mediabunny).toBe(true);
  expect((matrix.audio as Record<string, { mediabunny: boolean }>).opus!.mediabunny).toBe(true);
});

test("MediaRecorder WebM: read, trimmed to MP4 and to WebM", async () => {
  const page = await l.ctx.newPage();
  await page.goto(content.url);
  await clickAction(l, page);
  // Four 1-second chunks, however slow the machine.
  await waitFor(async () => {
    const t = (await l.probe.evaluate(() => window.spike.session())).tick as { name: string; chunks: number } | undefined;
    return t && t.name === "tab-action" && t.chunks >= 4 ? t : undefined;
  }, 30_000);
  await l.probe.evaluate(() => window.spike.send({ type: "offscreen-request", request: { type: "stop" } }));
  await page.close();
  const source = await l.probe.evaluate(() => window.spike.inspect("recordings/tab-action.webm"));
  const mp4 = await l.probe.evaluate(() => window.spike.convert("recordings/tab-action.webm", "mp4", 1, 3));
  const webm = await l.probe.evaluate(() => window.spike.convert("recordings/tab-action.webm", "webm", 1, 3));
  await save("convert", { source, mp4, webm });
  expect(source.metadataDuration).toBeNull();
  expect(source.duration).toBeGreaterThan(3.5);
  for (const out of [mp4, webm]) {
    expect(out.ok).toBe(true);
    const o = out.output!;
    expect(o.duration).toBeGreaterThan(1.8);
    expect(o.duration).toBeLessThan(2.2);
    expect(o.tracks.map((t) => t.type).sort()).toEqual(["audio", "video"]);
  }
  expect(mp4.output!.mimeType).toStartWith("video/mp4");
});

// The default (15 fps, 50%) on a 720p and a 1080p source, and the heaviest setting (24 fps, 100%) on 1080p.
const GIF_CASES = [
  { width: 1280, height: 720, fps: 15, scale: 0.5 },
  { width: 1920, height: 1080, fps: 15, scale: 0.5 },
  { width: 1920, height: 1080, fps: 24, scale: 1 },
];

for (const c of GIF_CASES) {
  test(`15-second GIF at ${c.fps} fps and ${c.scale * 100}% of a ${c.width}x${c.height} screen-like source`, async () => {
    const source = await l.probe.evaluate((c) => window.spike.synth(15, c.width, c.height, 30), c);
    const options = { fps: c.fps, scale: c.scale, start: 0, end: 15 };
    const worker = await l.probe.evaluate((o) => window.spike.gifInWorker("recordings/synth.webm", o), options);
    const page = await l.probe.evaluate((o) => window.spike.gifOnPage("recordings/synth.webm", o), options);
    await save(`gif-${c.width}x${c.height}-${c.fps}fps-${c.scale * 100}`, { source, worker, page });
    expect(worker.ok).toBe(true);
    const stats = worker.stats as { frames: number; width: number; height: number };
    expect(stats.frames).toBe(15 * c.fps);
    expect([stats.width, stats.height]).toEqual([c.width * c.scale, c.height * c.scale]);
    expect(worker.check).toEqual({ header: "GIF89a", width: c.width * c.scale, height: c.height * c.scale, trailer: true });
  });
}
