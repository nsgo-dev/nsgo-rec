// Loads the packed extension (artifacts/reel-chrome-<version>.zip, from bun run build && bun run zip) into Playwright's Chrome for Testing with fake media, and drives it as a user would: the toolbar action through CDP's Extensions.triggerAction, the action popup through chrome.extension.getViews (Playwright does not attach to action popups), and the extension's state through an extension page.
import { mkdtemp, readFile, rm, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium, type BrowserContext, type CDPSession, type Page } from "playwright";
import type { Meta } from "../../src/shared/recordings";
import type { RecState } from "../../src/shared/state";

const root = join(import.meta.dir, "../..");

// The unzipped extension, shared by every launch of a test file.
export async function unpack(): Promise<{ dir: string; ext: string; cleanup(): Promise<void> }> {
  const { version } = JSON.parse(await readFile(join(root, "package.json"), "utf8"));
  const zip = join(root, "artifacts", `reel-chrome-${version}.zip`);
  if (!(await stat(zip).catch(() => undefined))) throw new Error(`${zip} is missing; run bun run build && bun run zip first`);
  const dir = await mkdtemp(join(tmpdir(), "reel-chrome-e2e-"));
  const ext = join(dir, "extension");
  const unzip = Bun.spawnSync(["unzip", "-q", zip, "-d", ext], { stderr: "inherit" });
  if (unzip.exitCode !== 0) throw new Error(`unzip exited with ${unzip.exitCode}`);
  return { dir, ext, cleanup: () => rm(dir, { recursive: true, force: true }) };
}

export type Launched = {
  ctx: BrowserContext;
  id: string;
  // An extension page (the popup's HTML in a tab) for reading and changing the extension's storage.
  ext: Page;
  browser: CDPSession;
  close(): Promise<void>;
};

// fakeUi accepts every media prompt (--use-fake-ui-for-media-stream), which grants the microphone but breaks tab capture ("Requested device not found"), so only the microphone test uses it. window sizes the browser window instead of emulating a viewport: an emulated viewport draws the page smaller than its tab, whose size from tabs.get bounds the recording's, so Chrome would record the page above its own scale (aspect.spec.ts tests that case on purpose). pickTab makes Chrome's picker share the tab titled so instead of the entire screen, as a user who picks the picker's tab pane does.
export async function launch(ext: string, profile: string, o: { fakeUi?: boolean; window?: { width: number; height: number }; pickTab?: string } = {}): Promise<Launched> {
  const ctx = await chromium.launchPersistentContext(profile, {
    channel: "chromium",
    headless: process.env.E2E_HEADED !== "1",
    viewport: o.window ? null : { width: 480, height: 320 },
    // Playwright mutes audio by default, and a muted tab would hand tabCapture silence.
    ignoreDefaultArgs: ["--mute-audio"],
    args: [
      `--disable-extensions-except=${ext}`,
      `--load-extension=${ext}`,
      "--enable-unsafe-extension-debugging",
      "--use-fake-device-for-media-stream",
      ...(o.fakeUi ? ["--use-fake-ui-for-media-stream"] : []),
      ...(o.window ? [`--window-size=${o.window.width},${o.window.height}`] : []),
      "--auto-accept-this-tab-capture",
      o.pickTab ? `--auto-select-tab-capture-source-by-title=${o.pickTab}` : "--auto-select-desktop-capture-source=Entire screen",
      "--autoplay-policy=no-user-gesture-required",
      // Sound is rendered and captured, but nothing reaches the speakers of the machine running the tests.
      "--disable-audio-output",
      "--lang=en-US",
    ],
  });
  try {
    const sw = ctx.serviceWorkers()[0] ?? (await ctx.waitForEvent("serviceworker"));
    const id = new URL(sw.url()).host;
    const page = await ctx.newPage();
    await page.goto(`chrome-extension://${id}/src/popup/index.html`);
    await page.locator("main h1").waitFor();
    // The tests read the pages' English words. Chrome's own language follows the system's on macOS and Windows whatever --lang says, so the extension is set to English.
    await page.evaluate(() => chrome.storage.local.set({ "settings.v1": { language: "en" } }));
    const browser = await ctx.browser()!.newBrowserCDPSession();
    return { ctx, id, ext: page, browser, close: () => ctx.close() };
  } catch (e) {
    await ctx.close();
    throw e;
  }
}

export async function newProfile(): Promise<string> {
  return mkdtemp(join(tmpdir(), "reel-chrome-profile-"));
}

// A page to record: an animation and a 440 Hz tone, so a recording has moving video and sound.
export function serveContent(): { url: string; stop(): void } {
  const html = `<!doctype html><title>content</title><canvas id=c width=640 height=360></canvas><script>
const g = c.getContext("2d"); let i = 0;
(function draw(){ g.fillStyle="#fff"; g.fillRect(0,0,640,360); g.fillStyle="#E11D48"; g.fillRect((i+=4)%560,140,80,80); requestAnimationFrame(draw); })();
const ac = new AudioContext(); const o = ac.createOscillator(); const v = ac.createGain(); v.gain.value = 0.5; o.connect(v).connect(ac.destination); o.start();
</script>`;
  const server = Bun.serve({ port: 0, fetch: () => new Response(html, { headers: { "content-type": "text/html" } }) });
  return { url: `http://127.0.0.1:${server.port}/`, stop: () => server.stop(true) };
}

export const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

// Polls read until it returns a value, or throws after ms with what it saw last.
export async function waitFor<T>(what: string, read: () => Promise<T | undefined>, ms = 20_000): Promise<T> {
  const end = Date.now() + ms;
  for (;;) {
    const v = await read();
    if (v !== undefined) return v;
    if (Date.now() > end) throw new Error(`timed out waiting for ${what}`);
    await sleep(150);
  }
}

export function state(l: Launched): Promise<RecState> {
  return l.ext.evaluate(async () => ((await chrome.storage.session.get("rec")).rec ?? { phase: "idle" }) as RecState);
}

export function waitForState(l: Launched, what: string, ok: (s: RecState) => boolean, ms?: number): Promise<RecState> {
  return waitFor(what, async () => {
    const s = await state(l);
    return ok(s) ? s : undefined;
  }, ms);
}

export function badge(l: Launched): Promise<string> {
  return l.ext.evaluate(() => chrome.action.getBadgeText({}));
}

export async function setSettings(l: Launched, change: Record<string, unknown>): Promise<void> {
  await l.ext.evaluate(async (c) => {
    const got = (await chrome.storage.local.get("settings.v1"))["settings.v1"] ?? {};
    await chrome.storage.local.set({ "settings.v1": { ...got, ...c } });
  }, change);
}

// Clicks the toolbar action on the tab showing page, which opens the popup there and invokes the extension on that tab.
export async function clickAction(l: Launched, page: Page): Promise<void> {
  await page.bringToFront();
  const { targetInfos } = (await l.browser.send("Target.getTargets", { filter: [{ type: "tab" }] } as never)) as { targetInfos: { targetId: string; url: string }[] };
  const tab = targetInfos.find((t) => t.url === page.url());
  if (!tab) throw new Error(`no tab target for ${page.url()}`);
  await l.browser.send("Extensions.triggerAction" as never, { id: l.id, targetId: tab.targetId } as never);
}

// Finds the element with data-testid in the open action popup, once it shows, clicks it if asked, and returns its text.
export async function inPopup(l: Launched, testId: string, click: boolean): Promise<string> {
  const text = await l.ext.evaluate(
    async ([testId, click]) => {
      for (let i = 0; i < 100; i++) {
        const popup = chrome.extension.getViews({ type: "popup" })[0];
        const el = popup?.document.querySelector<HTMLElement>(`[data-testid="${testId}"]`);
        if (el) {
          if (click) el.click();
          return el.textContent ?? "";
        }
        await new Promise((r) => setTimeout(r, 150));
      }
      return null;
    },
    [testId, click] as const,
  );
  if (text === null) throw new Error(`the popup showed no ${testId}`);
  return text;
}

export async function clickInPopup(l: Launched, testId: string): Promise<void> {
  await inPopup(l, testId, true);
}

// Opens the popup on page's tab, fresh, and clicks testId in it.
export async function popupClick(l: Launched, page: Page, testId: string): Promise<void> {
  await closePopup(l);
  await clickAction(l, page);
  await clickInPopup(l, testId);
}

export async function closePopup(l: Launched): Promise<void> {
  await l.ext.evaluate(() => {
    for (const v of chrome.extension.getViews({ type: "popup" })) v.close();
  });
}

export function meta(l: Launched, id: string): Promise<Meta | null> {
  return l.ext.evaluate(async (id) => {
    const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings", { create: true });
    const h = await dir.getFileHandle(`${id}.json`).catch(() => null);
    return h ? (JSON.parse(await (await h.getFile()).text()) as Meta) : null;
  }, id);
}

// The names in the extension's OPFS recordings directory.
export function files(l: Launched): Promise<string[]> {
  return l.ext.evaluate(async () => {
    const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings", { create: true });
    const names: string[] = [];
    for await (const name of (dir as unknown as { keys(): AsyncIterable<string> }).keys()) names.push(name);
    return names.sort();
  });
}

// A recording's WebM, read out of OPFS.
export async function webm(l: Launched, id: string): Promise<Uint8Array> {
  const b64 = await l.ext.evaluate(async (id) => {
    const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings");
    const bytes = new Uint8Array(await (await (await dir.getFileHandle(`${id}.webm`)).getFile()).arrayBuffer());
    let s = "";
    for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
    return btoa(s);
  }, id);
  return Uint8Array.from(Buffer.from(b64, "base64"));
}

// Plays a recording in a video element on the extension page: its first frame decodes and playback moves on.
export function play(l: Launched, id: string): Promise<{ width: number; height: number; played: number; error?: string }> {
  return l.ext.evaluate(async (id) => {
    const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings");
    const file = await (await dir.getFileHandle(`${id}.webm`)).getFile();
    const video = document.createElement("video");
    video.muted = true;
    video.src = URL.createObjectURL(file);
    document.body.append(video);
    try {
      await new Promise<void>((resolve, reject) => {
        video.onloadeddata = () => resolve();
        video.onerror = () => reject(new Error(video.error?.message ?? "error"));
      });
      await video.play();
      await new Promise((r) => setTimeout(r, 600));
      return { width: video.videoWidth, height: video.videoHeight, played: video.currentTime };
    } catch (e) {
      return { width: 0, height: 0, played: 0, error: String(e) };
    } finally {
      video.pause();
      URL.revokeObjectURL(video.src);
      video.remove();
    }
  }, id);
}

export function offscreenCount(l: Launched): Promise<number> {
  return l.ext.evaluate(async () => (await chrome.runtime.getContexts({ contextTypes: [chrome.runtime.ContextType.OFFSCREEN_DOCUMENT] })).length);
}

// A file in the extension's OPFS recordings directory, read out: a recording's WebM or an export beside it.
export async function opfsBytes(l: Launched, name: string): Promise<Uint8Array | null> {
  const b64 = await l.ext.evaluate(async (name) => {
    const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings");
    const handle = await dir.getFileHandle(name).catch(() => null);
    if (!handle) return null;
    const bytes = new Uint8Array(await (await handle.getFile()).arrayBuffer());
    let s = "";
    for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
    return btoa(s);
  }, name);
  return b64 === null ? null : Uint8Array.from(Buffer.from(b64, "base64"));
}

// The names in the extension's OPFS recordings directory that start with prefix, sorted.
export function opfsNames(l: Launched, prefix: string): Promise<string[]> {
  return l.ext.evaluate(async (prefix) => {
    const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings");
    const names: string[] = [];
    for await (const name of (dir as unknown as { keys(): AsyncIterable<string> }).keys()) if (name.startsWith(prefix)) names.push(name);
    return names.sort();
  }, prefix);
}

// The editor tab for recording id, once its title field shows: the worker or the popup opens it.
export async function editorPage(l: Launched, id: string): Promise<Page> {
  const page = await waitFor(`the editor for ${id}`, async () => l.ctx.pages().find((p) => p.url().includes(`/src/editor/index.html?id=${id}`)));
  await page.getByTestId("title").waitFor({ timeout: 20_000 });
  return page;
}
