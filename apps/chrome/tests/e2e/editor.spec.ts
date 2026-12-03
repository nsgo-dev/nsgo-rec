// Editing and export (#44) end to end, in Chrome for Testing with fake media devices and the packed extension: a tab recorded from the popup opens in the editor when it is stopped; it is trimmed with the handles' keys, renamed, and saved as WebM, MP4 and GIF, each read back (duration, size, frame count) and downloaded to Reel/ under its title; an export is cancelled; the popup lists the recording under Recent and opens it again; an editor for a recording that is gone says so. Run bun run build && bun run zip first. Set E2E_SCREENSHOTS to a directory to keep screenshots of the editor and the popup there.
import { afterAll, beforeAll, expect, test } from "bun:test";
import { mkdir, readdir, rm, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { ALL_FORMATS, BufferSource, EncodedPacketSink, Input } from "mediabunny";
import type { Page } from "playwright";
import { gifSize, gifTimes } from "../../src/editor/estimate";
import { defaultTitle } from "../../src/shared/naming";
import type { RecState } from "../../src/shared/state";
import { clickAction, clickInPopup, closePopup, editorPage, inPopup, launch, meta, newProfile, opfsBytes, opfsNames, popupClick, serveContent, setSettings, unpack, waitFor, waitForState, type Launched } from "./harness";

let unpacked: Awaited<ReturnType<typeof unpack>>;
let content: ReturnType<typeof serveContent>;
let profile: string;
let l: Launched;
const shots = process.env.E2E_SCREENSHOTS;

beforeAll(async () => {
  unpacked = await unpack();
  content = serveContent();
  profile = await newProfile();
  // Downloads go to the profile's own folder, never the user's.
  await mkdir(join(profile, "Default"), { recursive: true });
  await writeFile(join(profile, "Default", "Preferences"), JSON.stringify({ download: { default_directory: join(profile, "Downloads"), prompt_for_download: false } }));
  l = await launch(unpacked.ext, profile);
  // Playwright, and any download behavior set through CDP, saves downloads under random names and ignores the name chrome.downloads asks for; Chrome's default behavior keeps it, Reel/ subfolder and all.
  await l.browser.send("Browser.setDownloadBehavior", { behavior: "default" });
});

afterAll(async () => {
  await l?.close();
  content?.stop();
  if (profile) await rm(profile, { recursive: true, force: true });
  await unpacked?.cleanup();
});

// A video file's duration, its video track's size and codec, its video frames (packets) in [from, to) seconds, and its audio codec.
async function inspect(bytes: Uint8Array, from = 0, to = Infinity) {
  const input = new Input({ source: new BufferSource(bytes), formats: ALL_FORMATS });
  const video = (await input.getPrimaryVideoTrack())!;
  const audio = await input.getPrimaryAudioTrack();
  let frames = 0;
  for await (const p of new EncodedPacketSink(video).packets(undefined, undefined, { metadataOnly: true })) if (p.timestamp >= from - 1e-3 && p.timestamp < to - 1e-3) frames++;
  return { duration: await input.computeDuration(), width: video.displayWidth, height: video.displayHeight, codec: video.codec, frames, audio: audio?.codec ?? null, mimeType: await input.getMimeType() };
}

// A GIF decoded by the browser's ImageDecoder: its frames, their total duration in milliseconds and its size.
function decodeGif(page: Page, name: string): Promise<{ frames: number; ms: number; width: number; height: number }> {
  return page.evaluate(async (name) => {
    const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings");
    const file = await (await dir.getFileHandle(name)).getFile();
    const decoder = new ImageDecoder({ data: await file.arrayBuffer(), type: "image/gif" });
    await decoder.tracks.ready;
    await decoder.completed;
    const frames = decoder.tracks.selectedTrack!.frameCount;
    let us = 0;
    let width = 0;
    let height = 0;
    for (let i = 0; i < frames; i++) {
      const { image } = await decoder.decode({ frameIndex: i });
      us += image.duration ?? 0;
      width = image.displayWidth;
      height = image.displayHeight;
      image.close();
    }
    decoder.close();
    return { frames, ms: Math.round(us / 1000), width, height };
  }, name);
}

type Download = { filename: string; state: string; mime: string };

function downloads(): Promise<Download[]> {
  return l.ext.evaluate(async () => (await chrome.downloads.search({ orderBy: ["startTime"] })).map((d) => ({ filename: d.filename, state: d.state, mime: d.mime })));
}

// The one export of recording id with extension ext in OPFS: each export gets a file of its own, and an older one of its format goes once no download reads it.
async function exportOf(ext: string): Promise<string> {
  const names = (await opfsNames(l, `${id}.export.`)).filter((n) => n.endsWith(ext));
  expect(names).toHaveLength(1);
  return names[0]!;
}

// The data-testid of the focused element.
function focused(page: Page): Promise<string | null> {
  return page.evaluate(() => document.activeElement?.getAttribute("data-testid") ?? null);
}

function sliderValue(editor: Page, testId: string): Promise<number> {
  return editor.getByTestId(testId).getAttribute("aria-valuenow").then(Number);
}

let id: string;
let editor: Page;

test("a stopped recording opens in the editor, which trims, renames and saves WebM, MP4 and GIF that read back as kept", async () => {
  await setSettings(l, { countdown: 0, source: "tab", tabAudio: true, microphone: false });
  const page = await l.ctx.newPage();
  await page.goto(content.url);
  await popupClick(l, page, "start");
  const rec = (await waitForState(l, "four chunks", (s) => s.phase === "recording" && s.chunks >= 4, 30_000)) as Extract<RecState, { phase: "recording" }>;
  id = rec.id;
  await popupClick(l, page, "stop");
  await waitForState(l, "the recording to be kept", (s) => s.phase === "idle" && s.lastId === id);

  // The worker opens the editor on its own, titled by the recording's start as desktop Reel names it.
  editor = await editorPage(l, id);
  const m = (await meta(l, id))!;
  expect(await editor.getByTestId("title").getAttribute("placeholder")).toBe(defaultTitle(new Date(m.createdAt)));
  const source = await inspect((await opfsBytes(l, `${id}.webm`))!);
  expect(await editor.getByTestId("meta").textContent()).toMatch(new RegExp(`^${source.width}×${source.height} · \\d+fps$`));
  const duration = await sliderValue(editor, "trim-end");
  expect(duration).toBeCloseTo(source.duration, 1);
  expect(await sliderValue(editor, "trim-start")).toBe(0);

  // End and Home take a handle as far as it goes: the start to a frame before the end, and back to the start.
  await editor.getByTestId("trim-start").press("End");
  expect(await sliderValue(editor, "trim-start")).toBeGreaterThan(duration - 0.1);
  await editor.getByTestId("trim-start").press("Home");
  expect(await sliderValue(editor, "trim-start")).toBe(0);

  // A second off each end with Shift and the arrow keys.
  await editor.getByTestId("trim-start").press("Shift+ArrowRight");
  await editor.getByTestId("trim-end").press("Shift+ArrowLeft");
  const start = await sliderValue(editor, "trim-start");
  const end = await sliderValue(editor, "trim-end");
  expect(start).toBe(1);
  expect(end).toBeCloseTo(duration - 1, 1);
  expect(await editor.getByTestId("range").textContent()).toStartWith("00:01 – ");
  expect(await editor.getByTestId("kept").textContent()).toContain(`Keep 00:0${Math.floor(end - start)}`);

  // The preview plays the kept part from its start and stops at its end, though MediaRecorder's WebM has no cues to seek with.
  await editor.getByTestId("preview").click();
  const playback = await editor.evaluate(async (end) => {
    const v = document.querySelector("video")!;
    const from = v.currentTime;
    for (let i = 0; i < 200 && !v.paused; i++) await new Promise((r) => setTimeout(r, 50));
    return { from, to: v.currentTime, paused: v.paused, pressed: document.querySelector('[data-testid="preview"]')!.getAttribute("aria-pressed"), end };
  }, end);
  expect(playback.from).toBeGreaterThanOrEqual(start - 0.05);
  expect(playback.from).toBeLessThan(start + 0.5);
  expect(playback.paused).toBe(true);
  expect(playback.to).toBeGreaterThanOrEqual(end - 0.1);
  expect(playback.to).toBeLessThan(end + 0.3);
  await waitFor("the preview to show paused", async () => ((await editor.getByTestId("preview").getAttribute("aria-pressed")) === "false" ? true : undefined));

  // The preview box has the recording's shape in a wide and in a tall window, so its dark background never shows beside or above the video.
  for (const size of [{ width: 1900, height: 900 }, { width: 900, height: 1400 }]) {
    await editor.setViewportSize(size);
    const shape = await editor.evaluate(() => {
      const v = document.querySelector("video")!;
      const box = document.querySelector('[data-testid="preview"]')!.getBoundingClientRect();
      return { box: box.width / box.height, video: v.videoWidth / v.videoHeight, height: box.height, maxHeight: innerHeight * 0.62 };
    });
    expect(Math.abs(shape.box / shape.video - 1)).toBeLessThan(0.01);
    expect(shape.height).toBeLessThanOrEqual(shape.maxHeight + 1);
  }

  // The title is kept with the recording and names the saved files.
  await editor.getByTestId("title").fill("E2E demo");
  await editor.getByTestId("title").blur();
  await waitFor("the title to be stored", async () => ((await meta(l, id))?.name === "E2E demo" ? true : undefined));

  if (shots) {
    await editor.setViewportSize({ width: 1280, height: 860 });
    await editor.screenshot({ path: join(shots, "editor-webm.png") });
  }

  const saveAndWait = async (n: number) => {
    await editor.getByTestId("save").click();
    await editor.getByTestId("saved").waitFor({ timeout: 60_000 });
    expect(await editor.getByTestId("error").count()).toBe(0);
    // Focus came back to Save once the export's progress and Cancel went.
    expect(await focused(editor)).toBe("save");
    await waitFor(`download ${n}`, async () => {
      const all = await downloads();
      return all.length === n && all.every((d) => d.state === "complete") ? true : undefined;
    });
  };

  // WebM, the default: the recording's own VP9 and Opus, copied.
  expect(await editor.getByTestId("codecs").textContent()).toBe("VP9 · Opus");
  await saveAndWait(1);
  const webm = await inspect((await opfsBytes(l, await exportOf(".webm")))!);
  const inRange = await inspect((await opfsBytes(l, `${id}.webm`))!, start, end);
  expect(webm.mimeType).toStartWith("video/webm");
  expect(webm.duration).toBeCloseTo(end - start, 0);
  expect(Math.abs(webm.duration - (end - start))).toBeLessThan(0.25);
  expect([webm.width, webm.height]).toEqual([source.width, source.height]);
  expect(Math.abs(webm.frames - inRange.frames)).toBeLessThanOrEqual(2);
  expect(webm.audio).toBe("opus");

  // MP4: H.264, with AAC where the browser has it (macOS, Windows) or Opus (Linux), which the editor points out.
  await editor.getByRole("radio", { name: "MP4" }).click();
  const codecs = (await editor.getByTestId("codecs").textContent())!;
  expect(codecs).toMatch(/^H\.264 · (AAC|Opus)$/);
  expect(await editor.getByTestId("opus-notice").count()).toBe(codecs.endsWith("Opus") ? 1 : 0);
  await saveAndWait(2);
  const mp4 = await inspect((await opfsBytes(l, await exportOf(".mp4")))!);
  expect(mp4.mimeType).toStartWith("video/mp4");
  expect(mp4.codec).toBe("avc");
  expect(mp4.audio).toBe(codecs.endsWith("AAC") ? "aac" : "opus");
  expect(Math.abs(mp4.duration - (end - start))).toBeLessThan(0.25);
  expect([mp4.width, mp4.height]).toEqual([source.width - (source.width % 2), source.height - (source.height % 2)]);
  expect(Math.abs(mp4.frames - inRange.frames)).toBeLessThanOrEqual(2);

  // GIF at the defaults, 15 fps and 50 %: one frame per 1/15 s of the range, at half the size, lasting as long as the range to within a frame (the handles' values are read rounded to milliseconds, so the slot count can differ by one; gif.test.ts checks the exact sum).
  await editor.getByRole("radio", { name: "GIF" }).click();
  expect(await editor.getByTestId("gif-fps").getByRole("radio", { checked: true }).textContent()).toBe("15 fps");
  expect(await editor.getByTestId("gif-scale").getByRole("radio", { checked: true }).textContent()).toBe("50%");
  expect(await editor.getByTestId("size").textContent()).toStartWith("≈ ");
  if (shots) await editor.screenshot({ path: join(shots, "editor-gif.png") });
  await saveAndWait(3);
  const gif = await decodeGif(editor, await exportOf(".gif"));
  const slots = gifTimes(start, end, 15).length;
  expect(gif.frames).toBeGreaterThan(slots - 3);
  expect(gif.frames).toBeLessThanOrEqual(slots + 1);
  expect(gif.ms % 10).toBe(0);
  expect(Math.abs(gif.ms - (end - start) * 1000)).toBeLessThanOrEqual(1000 / 15);
  expect({ width: gif.width, height: gif.height }).toEqual(gifSize(source.width, source.height, 50));
  if (shots) await editor.screenshot({ path: join(shots, "editor-saved.png") });

  // Each went to Downloads/Reel under the title, as a file of its type.
  const saved = await downloads();
  expect(saved.map((d) => d.filename.split(/[\\/]/).slice(-2).join("/"))).toEqual(["Reel/E2E demo.webm", "Reel/E2E demo.mp4", "Reel/E2E demo.gif"]);
  expect(saved.map((d) => d.mime)).toEqual(["video/webm", "video/mp4", "image/gif"]);
  expect((await readdir(join(profile, "Downloads", "Reel"))).sort()).toEqual(["E2E demo.gif", "E2E demo.mp4", "E2E demo.webm"]);
  expect((await stat(join(profile, "Downloads", "Reel", "E2E demo.mp4"))).size).toBe((await opfsBytes(l, await exportOf(".mp4")))!.length);
  expect(await editor.getByTestId("saved").textContent()).toStartWith("Saved to Reel");

  // Saving the same export again reuses the file, and Chrome numbers the name.
  await saveAndWait(4);
  expect((await downloads())[3]!.filename).toEndWith("E2E demo (1).gif");
});

test("Cancel stops an export: nothing is saved or left behind and no error shows; a new export of a format replaces its last", async () => {
  await editor.getByTestId("gif-fps").getByRole("radio", { name: "24 fps" }).click();
  await editor.getByTestId("gif-scale").getByRole("radio", { name: "100%" }).click();
  const before = (await downloads()).length;
  const gifs = await opfsNames(l, `${id}.export.`);
  // Cancel within the frame after Save, before the worker can have finished; focus goes from Save to Cancel while it runs.
  const cancelled = await editor.evaluate(async () => {
    const save = document.querySelector<HTMLElement>('[data-testid="save"]')!;
    save.focus();
    save.click();
    for (let i = 0; i < 100; i++) {
      await new Promise((r) => requestAnimationFrame(r));
      const cancel = document.querySelector<HTMLElement>('[data-testid="cancel"]');
      if (cancel) {
        await new Promise((r) => requestAnimationFrame(r));
        const focus = document.activeElement?.getAttribute("data-testid");
        cancel.click();
        return focus;
      }
    }
    return null;
  });
  expect(cancelled).toBe("cancel");
  await editor.getByTestId("save").waitFor();
  await waitFor("focus back on Save", async () => ((await focused(editor)) === "save" ? true : undefined));
  // The cancelled export left no file behind.
  expect(await opfsNames(l, `${id}.export.`)).toEqual(gifs);
  expect(await editor.getByTestId("progress").count()).toBe(0);
  expect(await editor.getByTestId("error").count()).toBe(0);
  expect(await editor.getByTestId("saved").count()).toBe(0);
  expect((await downloads()).length).toBe(before);

  // A GIF made with other options replaces the last one, whose file goes as no download reads it any more.
  await editor.getByTestId("gif-scale").getByRole("radio", { name: "25%" }).click();
  await editor.getByTestId("gif-fps").getByRole("radio", { name: "10 fps" }).click();
  await editor.getByTestId("save").click();
  await editor.getByTestId("saved").waitFor({ timeout: 60_000 });
  await waitFor("the older GIF to go", async () => {
    const now = (await opfsNames(l, `${id}.export.`)).filter((n) => n.endsWith(".gif"));
    return now.length === 1 && !gifs.includes(now[0]!) ? true : undefined;
  });
  await waitFor("the download", async () => ((await downloads()).length === before + 1 && (await downloads()).every((d) => d.state === "complete") ? true : undefined));
});

test("the popup lists the recording under Recent and opens it in the editor again", async () => {
  await editor.close();
  const page = await l.ctx.newPage();
  await page.goto(content.url);
  await closePopup(l);
  await clickAction(l, page);
  expect(await inPopup(l, "recent-item", false)).toMatch(/^E2E demo\d\d:0\d · Just now$/);
  await clickInPopup(l, "recent-item");
  const again = await editorPage(l, id);
  expect(await again.getByTestId("title").inputValue()).toBe("E2E demo");
  if (shots) {
    const popup = await l.ctx.newPage();
    await popup.goto(`chrome-extension://${l.id}/src/popup/index.html`);
    await popup.getByTestId("recent").waitFor();
    await popup.locator("main").screenshot({ path: join(shots, "popup-recent.png") });
    await popup.close();
  }
  await again.close();
  await page.close();
});

test("an editor for a recording that is gone says so", async () => {
  const page = await l.ctx.newPage();
  await page.goto(`chrome-extension://${l.id}/src/editor/index.html?id=0-gone`);
  expect(await page.getByTestId("message").textContent()).toBe("This recording is no longer here. Reel keeps recordings for a day.");
  await page.close();
});
