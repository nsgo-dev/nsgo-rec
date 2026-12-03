// A tab recorded at its own aspect: Chrome records a tab without size constraints at the screen's size, letterboxing a tab of another aspect with black bars (800×600 in headless Chrome for Testing), so a wide tab is recorded here and its recording read back, its size by Mediabunny and its edges from a decoded frame. Run bun run build && bun run zip first.
import { afterAll, beforeAll, expect, test } from "bun:test";
import { rm } from "node:fs/promises";
import { ALL_FORMATS, BufferSource, Input } from "mediabunny";
import type { RecState } from "../../src/shared/state";
import { launch, newProfile, popupClick, setSettings, unpack, waitForState, webm, type Launched } from "./harness";

// A page in one color, far from black, with a square that moves so the recording has frames to encode.
const BACKGROUND = [56, 189, 248];
const html = `<!doctype html><title>wide</title><style>html,body{margin:0;height:100%;background:rgb(${BACKGROUND.join(",")})}#s{position:fixed;top:40%;width:80px;height:80px;background:#E11D48}</style><div id=s></div><script>
let i = 0; (function move(){ s.style.left = ((i += 4) % 1200) + 100 + "px"; requestAnimationFrame(move); })();
</script>`;

let unpacked: Awaited<ReturnType<typeof unpack>>;
let server: ReturnType<typeof Bun.serve>;
let profile: string;
let l: Launched;

beforeAll(async () => {
  unpacked = await unpack();
  server = Bun.serve({ port: 0, fetch: () => new Response(html, { headers: { "content-type": "text/html" } }) });
  profile = await newProfile();
  // 1600×800 is the window; the tab is that less the browser's own bar, far from the screen's aspect.
  l = await launch(unpacked.ext, profile, { window: { width: 1600, height: 800 } });
});

afterAll(async () => {
  await l?.close();
  server?.stop(true);
  if (profile) await rm(profile, { recursive: true, force: true });
  await unpacked?.cleanup();
});

// The share of near-black pixels in each outermost row and column of the recording's frame at 1 second, decoded by a video element on the extension page.
function blackEdges(l: Launched, id: string): Promise<{ width: number; height: number; top: number; bottom: number; left: number; right: number }> {
  return l.ext.evaluate(async (id) => {
    const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings");
    const file = await (await dir.getFileHandle(`${id}.webm`)).getFile();
    const video = document.createElement("video");
    video.muted = true;
    video.src = URL.createObjectURL(file);
    try {
      await new Promise<void>((resolve, reject) => {
        video.onloadeddata = () => resolve();
        video.onerror = () => reject(new Error(video.error?.message ?? "error"));
      });
      await new Promise<void>((resolve) => {
        video.onseeked = () => resolve();
        video.currentTime = 1;
      });
      const { videoWidth: width, videoHeight: height } = video;
      const canvas = new OffscreenCanvas(width, height);
      const g = canvas.getContext("2d")!;
      g.drawImage(video, 0, 0);
      const black = (x: number, y: number, w: number, h: number) => {
        const d = g.getImageData(x, y, w, h).data;
        let n = 0;
        for (let i = 0; i < d.length; i += 4) if (Math.max(d[i]!, d[i + 1]!, d[i + 2]!) < 40) n++;
        return n / (w * h);
      };
      return { width, height, top: black(0, 0, width, 1), bottom: black(0, height - 1, width, 1), left: black(0, 0, 1, height), right: black(width - 1, 0, 1, height) };
    } finally {
      URL.revokeObjectURL(video.src);
    }
  }, id);
}

test("a tab of another aspect than the screen's is recorded at its own aspect, without black bars", async () => {
  await setSettings(l, { countdown: 0, source: "tab", tabAudio: false, microphone: false });
  const page = await l.ctx.newPage();
  await page.goto(server.url.href);
  try {
    const [width, height, screenAspect] = await page.evaluate(() => [innerWidth * devicePixelRatio, innerHeight * devicePixelRatio, screen.width / screen.height]);
    // Without the fix the tab would be letterboxed into the screen's aspect, so the two must differ for the test to tell.
    expect(Math.abs(width! / height! - screenAspect!)).toBeGreaterThan(0.2);
    await popupClick(l, page, "start");
    const rec = await waitForState(l, "two seconds recorded", (s) => s.phase === "recording" && s.chunks >= 2);
    await popupClick(l, page, "stop");
    const idle = await waitForState(l, "the recording to be kept", (s) => s.phase === "idle" && s.lastId !== undefined);
    const id = (idle as Extract<RecState, { phase: "idle" }>).lastId!;
    expect(id).toBe((rec as Extract<RecState, { phase: "recording" }>).id);

    const video = (await new Input({ source: new BufferSource(await webm(l, id)), formats: ALL_FORMATS }).getPrimaryVideoTrack())!;
    // The recording has the tab's aspect, within 1 %, rather than the screen's.
    expect(Math.abs(video.displayWidth / video.displayHeight / (width! / height!) - 1)).toBeLessThan(0.01);
    // And its size in device pixels, neither scaled up nor down, give or take Chrome rounding it to even.
    expect(Math.abs(video.displayWidth - width!)).toBeLessThanOrEqual(2);
    expect(Math.abs(video.displayHeight - height!)).toBeLessThanOrEqual(2);
    const edges = await blackEdges(l, id);
    expect({ width: edges.width, height: edges.height }).toEqual({ width: video.displayWidth, height: video.displayHeight });
    // The page's color reaches every edge: no row or column there is black.
    expect({ top: edges.top, bottom: edges.bottom, left: edges.left, right: edges.right }).toEqual({ top: 0, bottom: 0, left: 0, right: 0 });
  } finally {
    await page.close();
  }
});
