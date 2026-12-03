// A tab recorded at its own aspect: Chrome records a tab without size constraints at the screen's size, letterboxing a tab of another aspect with black bars (800×600 in headless Chrome for Testing), so a wide tab is recorded here and its recording read back, its size by Mediabunny and its edges from decoded frames. The page is also recorded at another size than the tab's (DevTools' device emulation draws it smaller than the tab, so tabs.get no longer gives its size) and while its window is resized, and that recording is exported. Run bun run build && bun run zip first. Set E2E_SCREENSHOTS to a directory to keep the frames checked there as PNGs.
import { afterAll, beforeAll, expect, test } from "bun:test";
import { mkdir, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { ALL_FORMATS, BufferSource, Input } from "mediabunny";
import type { RecState } from "../../src/shared/state";
import type { Page } from "playwright";
import { editorPage, launch, newProfile, opfsNames, popupClick, setSettings, unpack, waitFor, waitForState, webm, type Launched } from "./harness";

// A page in one color, far from black, with a square that moves so the recording has frames to encode.
const BACKGROUND = [56, 189, 248];
const html = `<!doctype html><title>wide</title><style>html,body{margin:0;height:100%;background:rgb(${BACKGROUND.join(",")})}#s{position:fixed;top:40%;width:80px;height:80px;background:#E11D48}</style><div id=s></div><script>
let i = 0; (function move(){ s.style.left = ((i += 4) % 1200) + 100 + "px"; requestAnimationFrame(move); })();
</script>`;

let unpacked: Awaited<ReturnType<typeof unpack>>;
let server: ReturnType<typeof Bun.serve>;
let profile: string;
let l: Launched;
const shots = process.env.E2E_SCREENSHOTS;

beforeAll(async () => {
  unpacked = await unpack();
  server = Bun.serve({ port: 0, fetch: () => new Response(html, { headers: { "content-type": "text/html" } }) });
  profile = await newProfile();
  // Downloads go to the profile's own folder, never the user's.
  await mkdir(join(profile, "Default"), { recursive: true });
  await writeFile(join(profile, "Default", "Preferences"), JSON.stringify({ download: { default_directory: join(profile, "Downloads"), prompt_for_download: false } }));
  // 1600×800 is the window; the tab is that less the browser's own bar, far from the screen's aspect.
  l = await launch(unpacked.ext, profile, { window: { width: 1600, height: 800 } });
});

afterAll(async () => {
  await l?.close();
  server?.stop(true);
  if (profile) await rm(profile, { recursive: true, force: true });
  await unpacked?.cleanup();
});

type Edges = { width: number; height: number; top: number; bottom: number; left: number; right: number; center: number[]; png?: string };

// The share of near-black pixels in each outermost row and column of a frame, and the color at the middle of its bottom tenth (below the moving square, which sits at 40 % of the page's height and is 80 px tall, so it never covers that point in a page taller than 160 px), of the video file name in the extension's OPFS recordings directory (a recording or an export) at second at, or at its last frame for Infinity, decoded by a video element on the extension page. With E2E_SCREENSHOTS the frame is saved there as shot.png.
async function frameEdges(l: Launched, name: string, at: number, shot?: string): Promise<Edges> {
  const edges = await l.ext.evaluate(
    async ([name, at, png]) => {
      const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings");
      const file = await (await dir.getFileHandle(name)).getFile();
      const video = document.createElement("video");
      video.muted = true;
      video.src = URL.createObjectURL(file);
      try {
        await new Promise<void>((resolve, reject) => {
          video.onloadeddata = () => resolve();
          video.onerror = () => reject(new Error(video.error?.message ?? "error"));
        });
        // MediaRecorder's WebM has no duration; seeking past its end lands on its last frame.
        await new Promise<void>((resolve) => {
          video.onseeked = () => resolve();
          video.currentTime = Number.isFinite(at) ? at : 1e6;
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
        const center = [...g.getImageData(Math.floor(width / 2), Math.floor(height * 0.9), 1, 1).data.slice(0, 3)];
        const edges: Edges = { width, height, top: black(0, 0, width, 1), bottom: black(0, height - 1, width, 1), left: black(0, 0, 1, height), right: black(width - 1, 0, 1, height), center };
        if (png) {
          const bytes = new Uint8Array(await (await canvas.convertToBlob({ type: "image/png" })).arrayBuffer());
          let s = "";
          for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
          edges.png = btoa(s);
        }
        return edges;
      } finally {
        URL.revokeObjectURL(video.src);
      }
    },
    [name, at, !!(shots && shot)] as const,
  );
  if (shots && shot && edges.png) await writeFile(join(shots, `${shot}.png`), Buffer.from(edges.png, "base64"));
  return edges;
}

const NO_BARS = { top: 0, bottom: 0, left: 0, right: 0 };
const bars = (e: Edges) => ({ top: e.top, bottom: e.bottom, left: e.left, right: e.right });
const near = (a: number, b: number) => Math.abs(a / b - 1);

// Records page from the popup's Start until ready says so, stops, and returns the recording's id.
async function recordTab(page: Page, ready: (chunks: number) => boolean): Promise<string> {
  await popupClick(l, page, "start");
  const rec = (await waitForState(l, "the recording to go on", (s) => s.phase === "recording" && ready(s.chunks), 30_000)) as Extract<RecState, { phase: "recording" }>;
  await popupClick(l, page, "stop");
  await waitForState(l, "the recording to be kept", (s) => s.phase === "idle" && s.lastId === rec.id);
  return rec.id;
}

// The page's own size in CSS pixels, which is what is drawn and captured.
const pageSize = (page: Page) => page.evaluate(() => ({ width: innerWidth, height: innerHeight }));

test("a tab of another aspect than the screen's is recorded at its own aspect, without black bars", async () => {
  await setSettings(l, { countdown: 0, source: "tab", tabAudio: false, microphone: false });
  const page = await l.ctx.newPage();
  await page.goto(server.url.href);
  try {
    const [width, height, screenAspect] = await page.evaluate(() => [innerWidth * devicePixelRatio, innerHeight * devicePixelRatio, screen.width / screen.height]);
    // Without the fix the tab would be letterboxed into the screen's aspect, so the two must differ for the test to tell.
    expect(Math.abs(width! / height! - screenAspect!)).toBeGreaterThan(0.2);
    const id = await recordTab(page, (chunks) => chunks >= 2);

    const video = (await new Input({ source: new BufferSource(await webm(l, id)), formats: ALL_FORMATS }).getPrimaryVideoTrack())!;
    // The recording has the tab's aspect, within 1 %, rather than the screen's.
    expect(near(video.displayWidth / video.displayHeight, width! / height!)).toBeLessThan(0.01);
    // And its size in device pixels, neither scaled up nor down, give or take Chrome rounding it to even.
    expect(Math.abs(video.displayWidth - width!)).toBeLessThanOrEqual(2);
    expect(Math.abs(video.displayHeight - height!)).toBeLessThanOrEqual(2);
    const edges = await frameEdges(l, `${id}.webm`, 1, "tab-aspect");
    expect({ width: edges.width, height: edges.height }).toEqual({ width: video.displayWidth, height: video.displayHeight });
    // The page's color reaches every edge: no row or column there is black.
    expect(bars(edges)).toEqual(NO_BARS);
  } finally {
    await page.close();
  }
});

test("a page drawn at another size than its tab is recorded at the page's own aspect, without black bars", async () => {
  await setSettings(l, { countdown: 0, source: "tab", tabAudio: false, microphone: false });
  const page = await l.ctx.newPage();
  await page.goto(server.url.href);
  const cdp = await l.ctx.newCDPSession(page);
  try {
    // DevTools' device emulation draws the page at 1000×500 inside a tab that stays 1600 wide, as a side panel or docked DevTools leave the page less room than its tab: tabs.get still reports the tab's size, not the page's.
    await cdp.send("Emulation.setDeviceMetricsOverride", { width: 1000, height: 500, deviceScaleFactor: 0, mobile: false });
    const own = await pageSize(page);
    expect(own).toEqual({ width: 1000, height: 500 });
    await page.bringToFront();
    const [tab] = await l.ext.evaluate(async () => (await chrome.tabs.query({ active: true })).map((t) => ({ width: t.width!, height: t.height! })));
    // The tab's aspect is far enough from the page's for a recording at the tab's to show.
    expect(near(tab!.width / tab!.height, own.width / own.height)).toBeGreaterThan(0.05);
    const id = await recordTab(page, (chunks) => chunks >= 3);

    const frames = [await frameEdges(l, `${id}.webm`, 1, "page-smaller-than-tab-1s"), await frameEdges(l, `${id}.webm`, Infinity, "page-smaller-than-tab-end")];
    const video = (await new Input({ source: new BufferSource(await webm(l, id)), formats: ALL_FORMATS }).getPrimaryVideoTrack())!;
    expect(near(video.displayWidth / video.displayHeight, own.width / own.height)).toBeLessThan(0.01);
    for (const edges of frames) {
      expect(near(edges.width / edges.height, own.width / own.height)).toBeLessThan(0.01);
      expect(bars(edges)).toEqual(NO_BARS);
    }
  } finally {
    await cdp.detach().catch(() => undefined);
    await page.close();
  }
});

test("a tab resized while it is recorded follows the page's new size without black bars, and the recording exports", async () => {
  await setSettings(l, { countdown: 0, source: "tab", tabAudio: false, microphone: false });
  const page = await l.ctx.newPage();
  await page.goto(server.url.href);
  const cdp = await l.ctx.newCDPSession(page);
  const { windowId } = (await cdp.send("Browser.getWindowForTarget")) as { windowId: number };
  const before = await pageSize(page);
  let editor: Page | undefined;
  try {
    let resized = false;
    let after = before;
    const id = await recordTab(page, (chunks) => {
      if (chunks >= 2 && !resized) {
        resized = true;
        // From wide to almost square, mid-recording.
        void cdp.send("Browser.setWindowBounds", { windowId, bounds: { width: 900, height: 900 } }).then(async () => (after = await pageSize(page)));
      }
      return resized && chunks >= 5;
    });
    expect(near(after.width / after.height, before.width / before.height)).toBeGreaterThan(0.2);

    // The start is recorded at the page's first size and the end at its second, each filling the frame.
    const first = await frameEdges(l, `${id}.webm`, 0.5, "resized-start");
    const last = await frameEdges(l, `${id}.webm`, Infinity, "resized-end");
    expect(near(first.width / first.height, before.width / before.height)).toBeLessThan(0.01);
    expect(bars(first)).toEqual(NO_BARS);
    expect(near(last.width / last.height, after.width / after.height)).toBeLessThan(0.01);
    expect(bars(last)).toEqual(NO_BARS);

    // Every format saves: WebM keeps each frame's own size; MP4 and GIF have one size, the recording's first, and fit the later frames inside it whole.
    editor = await editorPage(l, id);
    for (const [format, ext] of [["WebM", ".webm"], ["MP4", ".mp4"], ["GIF", ".gif"]] as const) {
      const previous = await opfsNames(l, `${id}.export.`);
      await editor.getByRole("radio", { name: format }).click();
      await editor.getByTestId("save").click();
      await editor.getByTestId("saved").waitFor({ timeout: 60_000 });
      expect(await editor.getByTestId("error").count()).toBe(0);
      const name = await waitFor(`the ${format} export`, async () => (await opfsNames(l, `${id}.export.`)).find((n) => n.endsWith(ext) && !previous.includes(n)));
      if (ext === ".gif") continue;
      const end = await frameEdges(l, name, Infinity, `resized-export-end${ext.replace(".", "-")}`);
      // The last frame decodes and shows the page, not a corrupt or empty picture.
      expect(end.center.every((c, i) => Math.abs(c - BACKGROUND[i]!) < 24)).toBe(true);
      if (ext === ".webm") expect({ width: end.width, height: end.height, ...bars(end) }).toEqual({ width: last.width, height: last.height, ...NO_BARS });
      else expect(near(end.width / end.height, first.width / first.height)).toBeLessThan(0.01);
    }
  } finally {
    await editor?.close();
    await cdp.send("Browser.setWindowBounds", { windowId, bounds: { width: 1600, height: 800 } }).catch(() => undefined);
    await cdp.detach().catch(() => undefined);
    await page.close();
  }
});
