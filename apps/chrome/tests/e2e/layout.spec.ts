// Languages, settings and accessibility (#45) end to end, in Chrome for Testing with the packed extension: in each of the 16 languages the popup (360 pixels wide) in its idle, error, countdown, recording and discarded states, the editor (1280 pixels) with each format, the settings page and the microphone permission page show every word without clipping or overflow, set the page's language, and name every control for screen readers; the popup and the settings page are used with the keyboard alone; the settings page saves each choice into settings.v1, which the popup, the worker and the editor follow, and switches the language at once; a tab Chrome does not let extensions record is reported in words of its own. Run bun run build && bun run zip first. Set E2E_SCREENSHOTS to a directory to keep screenshots there.
import { afterAll, beforeAll, beforeEach, expect, test } from "bun:test";
import { rm } from "node:fs/promises";
import { join } from "node:path";
import type { Page } from "playwright";
import { matchLang } from "../../src/shared/i18n";
import type { RecState } from "../../src/shared/state";
import { editorPage, launch, newProfile, play, popupClick, serveContent, setSettings, sleep, unpack, waitFor, waitForState, type Launched } from "./harness";

let unpacked: Awaited<ReturnType<typeof unpack>>;
let content: ReturnType<typeof serveContent>;
let profile: string;
let l: Launched;
let recordingId: string;
const shots = process.env.E2E_SCREENSHOTS;

// Desktop Reel's 16 languages, the extension's.
const LANGS = ["en", "zh-Hans", "zh-Hant", "ja", "ko", "es", "pt-BR", "fr", "de", "ru", "it", "tr", "id", "vi", "th", "pl"];

beforeAll(async () => {
  unpacked = await unpack();
  content = serveContent();
  profile = await newProfile();
  l = await launch(unpacked.ext, profile);
  // One real recording, for the editor and the popup's Recent list.
  await setSettings(l, { countdown: 0, source: "tab", tabAudio: true, microphone: false });
  const page = await l.ctx.newPage();
  await page.goto(content.url);
  await popupClick(l, page, "start");
  const rec = (await waitForState(l, "three chunks", (s) => s.phase === "recording" && s.chunks >= 3, 30_000)) as Extract<RecState, { phase: "recording" }>;
  recordingId = rec.id;
  await popupClick(l, page, "stop");
  await waitForState(l, "the recording to be kept", (s) => s.phase === "idle" && s.lastId === recordingId);
  await (await editorPage(l, recordingId)).close();
  await page.close();
});

// Each test starts in English, whatever the one before it left; Chrome's own language is the system's on macOS and Windows, whatever --lang says.
beforeEach(async () => {
  if (l) await setSettings(l, { language: "en" });
});

afterAll(async () => {
  await l?.close();
  content?.stop();
  if (profile) await rm(profile, { recursive: true, force: true });
  await unpacked?.cleanup();
});

type Problem = { what: string; text: string; scroll: string; client: string };

// Everything on the page that is cut off or spills out of its box: an element whose content is wider or taller than it (clipped by overflow, ellipsis or a fixed height, or overlapping what is next to it), and a page wider than the window. The timeline's handles and playhead stand out of the track on purpose, and the preview's video is scaled to fit.
function clipped(page: Page): Promise<Problem[]> {
  return page.evaluate(() => {
    const out: Problem[] = [];
    const doc = document.documentElement;
    if (doc.scrollWidth > window.innerWidth + 1) out.push({ what: "page", text: "", scroll: String(doc.scrollWidth), client: String(window.innerWidth) });
    for (const el of document.querySelectorAll<HTMLElement>("main *")) {
      if (el.closest('[data-testid="timeline"], [data-testid="preview"], svg, select, option')) continue;
      const style = getComputedStyle(el);
      if (style.display === "none" || style.visibility === "hidden" || el.clientWidth === 0) continue;
      if (style.overflowX === "auto" || style.overflowX === "scroll") continue;
      // A trim handle at either end stands half its width (8 pixels) out of the timeline and whatever holds it.
      const slack = el.querySelector('[data-testid="timeline"]') ? 9 : 1;
      const wide = el.scrollWidth > el.clientWidth + slack;
      const tall = el.scrollHeight > el.clientHeight + 1;
      if (wide || tall) {
        const what = `${el.tagName.toLowerCase()}${el.dataset.testid ? `[${el.dataset.testid}]` : ""}.${String(el.className).split(" ").slice(0, 3).join(".")}`;
        out.push({ what, text: (el.textContent ?? "").slice(0, 60), scroll: `${el.scrollWidth}×${el.scrollHeight}`, client: `${el.clientWidth}×${el.clientHeight}` });
      }
    }
    return out;
  });
}

// Controls without a name a screen reader can say: buttons, links, form fields and ARIA widgets need text, a label or aria-label(ledby).
function unnamed(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const name = (el: Element): string => {
      const label = el.getAttribute("aria-label");
      if (label) return label;
      const by = el.getAttribute("aria-labelledby");
      if (by) return by.split(" ").map((id) => document.getElementById(id)?.textContent ?? "").join(" ");
      if (el.id) {
        const forLabel = document.querySelector(`label[for="${el.id}"]`);
        if (forLabel) return forLabel.textContent ?? "";
      }
      return (el.textContent ?? "") + (el.getAttribute("title") ?? "");
    };
    const controls = document.querySelectorAll("button, a, input, select, [role=radio], [role=radiogroup], [role=switch], [role=slider], [role=progressbar], [role=timer], [role=group]");
    return [...controls].filter((el) => name(el).trim() === "").map((el) => el.outerHTML.slice(0, 120));
  });
}

async function check(page: Page, where: string, lang: string): Promise<void> {
  await page.locator("main").first().waitFor();
  expect({ where, problems: await clipped(page) }).toEqual({ where, problems: [] });
  expect({ where, unnamed: await unnamed(page) }).toEqual({ where, unnamed: [] });
  expect({ where, lang: await page.evaluate(() => document.documentElement.lang) }).toEqual({ where, lang });
}

async function extPage(path: string, width: number, height: number): Promise<Page> {
  const page = await l.ctx.newPage();
  await page.setViewportSize({ width, height });
  await page.goto(`chrome-extension://${l.id}/${path}`);
  return page;
}

function setState(s: RecState): Promise<void> {
  return l.ext.evaluate((s) => chrome.storage.session.set({ rec: s }), s);
}

// A recording cut off by a crash, for the popup's recovery card: a Meta that still says "recording" beside a WebM.
async function addInterrupted(id: string): Promise<void> {
  await l.ext.evaluate(async (id) => {
    const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings", { create: true });
    for (const [name, text] of [
      [`${id}.webm`, "webm"],
      [`${id}.json`, JSON.stringify({ id, createdAt: Date.now() - 65_000, source: "tab", mimeType: "video/webm", state: "recording" })],
    ] as const) {
      const w = await (await dir.getFileHandle(name, { create: true })).createWritable();
      await w.write(text);
      await w.close();
    }
  }, id);
}

async function removeRecording(id: string): Promise<void> {
  await l.ext.evaluate(async (id) => {
    const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle("recordings");
    for (const name of [`${id}.webm`, `${id}.json`]) await dir.removeEntry(name).catch(() => undefined);
  }, id);
}

const now = Date.now();
// The popup's states, each with its longest words: the permission error, a crash recovery card above the source choices and Recent, the countdown, a recording that lost its microphone, and a discard with Undo.
const POPUP_STATES: { name: string; state: RecState; shows: string }[] = [
  { name: "idle-permission", state: { phase: "idle", error: { kind: "record", detail: "NotAllowedError: Permission denied by system" } }, shows: '[data-testid="error"]' },
  { name: "idle-page", state: { phase: "idle", error: { kind: "record", detail: "Error: Chrome pages cannot be captured." } }, shows: '[data-testid="error"]' },
  { name: "idle-space", state: { phase: "idle", error: { kind: "space" } }, shows: '[data-testid="error"]' },
  { name: "countdown", state: { phase: "countdown", id: "x", source: "tab", left: 3 }, shows: 'section[data-testid="countdown"]' },
  { name: "recording", state: { phase: "recording", id: "x", source: "screen", startedAt: now, elapsedMs: 0, chunks: 0, bytes: 0, mic: "unavailable" }, shows: '[data-testid="mic-unavailable"]' },
  { name: "discarded", state: { phase: "discarded", id: "x", until: now + 3_600_000, durationMs: 5_000 }, shows: '[data-testid="discarded"]' },
];

test("every language fits the popup at 360 pixels, the editor at 1280, the settings and the permission page, with every control named", async () => {
  const interrupted = `${Date.now() - 1000}-abcdef`;
  await addInterrupted(interrupted);
  try {
    for (const lang of LANGS) {
      await setSettings(l, { language: lang, microphone: false, source: "window" });
      const popup = await extPage("src/popup/index.html", 360, 900);
      await check(popup, `${lang} popup idle`, lang);
      expect(await popup.getByTestId("interrupted").count()).toBe(1);
      expect(await popup.getByTestId("recent-item").count()).toBe(1);
      if (shots) await popup.locator("main").screenshot({ path: join(shots, `popup-${lang}.png`) });
      for (const { name, state, shows } of POPUP_STATES) {
        await setState(state);
        await popup.locator(shows).waitFor();
        // The three idle errors share their element; the state's change reaches the popup within a moment.
        await sleep(150);
        await check(popup, `${lang} popup ${name}`, lang);
      }
      await setState({ phase: "idle" });
      await popup.close();

      const editor = await extPage(`src/editor/index.html?id=${recordingId}`, 1280, 800);
      await editor.getByTestId("title").waitFor();
      for (const format of ["WebM", "MP4", "GIF"]) {
        await editor.getByTestId("format").getByRole("radio", { name: format }).click();
        await check(editor, `${lang} editor ${format}`, lang);
      }
      if (shots && (lang === "en" || lang === "de")) await editor.screenshot({ path: join(shots, `editor-gif-${lang}.png`) });
      await editor.close();

      const options = await extPage("src/options/index.html", 640, 1000);
      await options.getByTestId("language").waitFor();
      await check(options, `${lang} settings`, lang);
      if (shots && (lang === "en" || lang === "de" || lang === "ja")) await options.screenshot({ path: join(shots, `settings-${lang}.png`), fullPage: true });
      await options.close();

      const permission = await extPage("src/permission/index.html", 640, 600);
      await permission.getByTestId("permission").waitFor();
      await check(permission, `${lang} permission`, lang);
      await permission.close();
    }
  } finally {
    await removeRecording(interrupted);
    await setSettings(l, { language: "en", source: "tab" });
  }
}, 300_000);

// The data-testid, or else the role and name, of the focused element.
function focusedName(page: Page): Promise<string> {
  return page.evaluate(() => {
    const el = document.activeElement as HTMLElement | null;
    if (!el || el === document.body) return "";
    return el.dataset.testid ?? el.closest("[data-testid]")?.getAttribute("data-testid") ?? `${el.getAttribute("role") ?? el.tagName.toLowerCase()}`;
  });
}

async function tabOrder(page: Page, presses: number): Promise<string[]> {
  const seen: string[] = [];
  for (let i = 0; i < presses; i++) {
    await page.keyboard.press("Tab");
    seen.push(await focusedName(page));
  }
  return seen;
}

test("the popup is used with the keyboard alone: Tab reaches every control once, the arrow keys change a choice", async () => {
  const popup = await extPage("src/popup/index.html", 360, 900);
  await popup.getByTestId("start").waitFor();
  expect(await tabOrder(popup, 8)).toEqual(["settings", "source", "tab-audio", "microphone", "countdown", "start", "recent-item", "shortcut-link"]);
  // On the source group the arrow keys move the choice, and the focus with it.
  await popup.getByTestId("source").getByRole("radio", { checked: true }).focus();
  await popup.keyboard.press("ArrowRight");
  await popup.getByTestId("source").getByRole("radio", { name: "Window", checked: true }).waitFor();
  expect(await popup.evaluate(() => document.activeElement?.textContent)).toBe("Window");
  await popup.close();
  await setSettings(l, { source: "tab" });
});

test("the settings page saves each choice into settings.v1 and switches its language at once", async () => {
  const options = await extPage("src/options/index.html", 640, 1000);
  await options.getByTestId("language").waitFor();
  const order = await tabOrder(options, 10);
  expect(order).toEqual(["language", "countdown", "tab-audio", "microphone", "bitrate", "format", "gif-fps", "gif-scale", "change-shortcut", "privacy"]);

  // Keyboard alone: the arrow keys on the focused groups, Space on a switch.
  await options.getByTestId("countdown").getByRole("radio", { checked: true }).focus();
  await options.keyboard.press("ArrowRight");
  await options.keyboard.press("ArrowRight");
  await options.getByTestId("bitrate").getByRole("radio", { checked: true }).focus();
  await options.keyboard.press("ArrowRight");
  await options.getByTestId("format").getByRole("radio", { name: "GIF" }).click();
  await options.getByTestId("gif-fps").getByRole("radio", { name: "24 fps" }).click();
  await options.getByTestId("gif-scale").getByRole("radio", { name: "25%" }).click();
  await options.getByTestId("tab-audio").focus();
  await options.keyboard.press("Space");
  const stored = () => l.ext.evaluate(async () => (await chrome.storage.local.get("settings.v1"))["settings.v1"] as Record<string, unknown>);
  const saved = await waitFor("the settings to be saved", async () => {
    const s = await stored();
    return s.bitrate === "high" && s.gifScale === 25 && s.tabAudio === false ? s : undefined;
  });
  expect(saved).toMatchObject({ countdown: 5, bitrate: "high", format: "gif", gifFPS: 24, gifScale: 25, tabAudio: false });

  // The language applies to the page at once, and to the popup and the editor when they open.
  await options.getByTestId("language").selectOption("ja");
  await options.waitForFunction(() => document.documentElement.lang === "ja");
  expect(await options.locator("h1").textContent()).toBe("Reel 設定");
  expect(await options.title()).toBe("Reel 設定");
  if (shots) await options.screenshot({ path: join(shots, "settings-ja-changed.png"), fullPage: true });
  const popup = await extPage("src/popup/index.html", 360, 900);
  expect(await popup.getByTestId("start").textContent()).toBe("録画を開始");
  expect(await popup.getByTestId("countdown").getByRole("radio", { checked: true }).textContent()).toBe("5 秒");
  await popup.close();
  // The editor starts from the format and GIF options of the settings.
  const editor = await extPage(`src/editor/index.html?id=${recordingId}`, 1280, 800);
  await editor.getByTestId("title").waitFor();
  expect(await editor.getByTestId("format").getByRole("radio", { checked: true }).textContent()).toBe("GIF");
  expect(await editor.getByTestId("gif-fps").getByRole("radio", { checked: true }).textContent()).toBe("24 fps");
  await editor.close();

  // Same as Chrome follows the browser's language again.
  const chromeLang = matchLang(await options.evaluate(() => chrome.i18n.getUILanguage()));
  await options.getByTestId("language").selectOption({ index: 0 });
  await options.waitForFunction((lang) => document.documentElement.lang === lang, chromeLang);
  expect(await options.getByTestId("language").inputValue()).toBe("");
  await options.close();
  await setSettings(l, { countdown: 0, bitrate: "standard", format: "webm", gifFPS: 15, gifScale: 50, tabAudio: true });
});

test("the popup's gear opens the settings page", async () => {
  // Chrome focuses a settings tab already open instead of opening another.
  for (const p of l.ctx.pages()) if (p.url().includes("/src/options/index.html")) await p.close();
  const popup = await extPage("src/popup/index.html", 360, 900);
  const opened = l.ctx.waitForEvent("page", { predicate: (p) => p.url().includes("/src/options/index.html") });
  await popup.getByTestId("settings").click();
  const options = await opened;
  await options.getByTestId("language").waitFor();
  await options.close();
  if (!popup.isClosed()) await popup.close();
});

test("a recording in high quality records and plays", async () => {
  await setSettings(l, { countdown: 0, source: "tab", bitrate: "high" });
  const page = await l.ctx.newPage();
  await page.goto(content.url);
  await popupClick(l, page, "start");
  const rec = (await waitForState(l, "two chunks", (s) => s.phase === "recording" && s.chunks >= 2, 30_000)) as Extract<RecState, { phase: "recording" }>;
  await popupClick(l, page, "stop");
  await waitForState(l, "the recording to be kept", (s) => s.phase === "idle" && s.lastId === rec.id);
  await (await editorPage(l, rec.id)).close();
  const played = await play(l, rec.id);
  expect(played.error).toBeUndefined();
  expect(played.width).toBeGreaterThan(0);
  await page.close();
  await setSettings(l, { bitrate: "standard" });
});

test("a tab Chrome does not let the extension record says so in its own words", async () => {
  const page = await l.ctx.newPage();
  await page.goto("chrome://version");
  // The worker is asked to record a tab the extension was never invoked on, as Chrome's own pages always are.
  // Without the tabs permission the extension cannot query tabs by URL; the page is the active tab once it is in front.
  await page.bringToFront();
  const tabId = await l.ext.evaluate(async () => (await chrome.tabs.query({ active: true, lastFocusedWindow: true }))[0]?.id);
  expect(tabId).toBeNumber();
  await l.ext.evaluate((tabId) => chrome.runtime.sendMessage({ to: "background", type: "start", source: "tab", tabId }), tabId);
  const s = await waitForState(l, "the start to fail", (s) => s.phase === "idle" && !!s.error);
  expect(s.phase === "idle" && s.error?.kind).toBe("record");
  const popup = await extPage("src/popup/index.html", 360, 900);
  expect(await popup.getByTestId("error").textContent()).toBe("Chrome doesn't let extensions record this page. Open another tab, or record the window or screen.");
  await popup.close();
  await page.close();
  await setState({ phase: "idle" });
});
