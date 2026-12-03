// Recording (#43) end to end, in Chrome for Testing with fake media devices and the packed extension: a tab recorded from the popup with its countdown and badge, stopped and played back from OPFS; the worker killed mid-recording; Discard and Undo; Stop after the offscreen document died, and a cut-off recording discarded with Undo; the recorded tab closed; the screen through Chrome's picker; the microphone permission page and a recording with the microphone; and a recording cut off by a browser crash, recovered from the popup on the next start. Run bun run build && bun run zip first.
import { afterAll, beforeAll, expect, test } from "bun:test";
import { rm } from "node:fs/promises";
import { ALL_FORMATS, BufferSource, Input } from "mediabunny";
import type { Page } from "playwright";
import type { RecState } from "../../src/shared/state";
import {
  badge,
  clickAction,
  clickInPopup,
  closePopup,
  files,
  inPopup,
  launch,
  meta,
  newProfile,
  offscreenCount,
  play,
  popupClick,
  serveContent,
  setSettings,
  sleep,
  state,
  unpack,
  waitFor,
  waitForState,
  webm,
  type Launched,
} from "./harness";

type Recording = Extract<RecState, { phase: "recording" }>;

let unpacked: Awaited<ReturnType<typeof unpack>>;
let content: ReturnType<typeof serveContent>;
let profile: string;
let l: Launched;
let fake: { l: Launched; profile: string } | undefined;

// The browser with the fake media UI, launched by the first test that needs it.
async function fakeUi(): Promise<Launched> {
  if (!fake) {
    const profile = await newProfile();
    fake = { l: await launch(unpacked.ext, profile, { fakeUi: true }), profile };
  }
  return fake.l;
}

beforeAll(async () => {
  unpacked = await unpack();
  content = serveContent();
  profile = await newProfile();
  l = await launch(unpacked.ext, profile);
});

afterAll(async () => {
  await l?.close();
  await fake?.l.close();
  if (fake) await rm(fake.profile, { recursive: true, force: true });
  content?.stop();
  if (profile) await rm(profile, { recursive: true, force: true });
  await unpacked?.cleanup();
});

async function inspect(bytes: Uint8Array) {
  const input = new Input({ source: new BufferSource(bytes), formats: ALL_FORMATS });
  const tracks = await input.getTracks();
  return { mimeType: await input.getMimeType(), duration: await input.computeDuration(), tracks: tracks.map((t) => t.type).sort() };
}

async function contentTab(): Promise<Page> {
  const page = await l.ctx.newPage();
  await page.goto(content.url);
  return page;
}

function recordingWith(chunks: number): (s: RecState) => boolean {
  return (s) => s.phase === "recording" && s.chunks >= chunks;
}

async function stopFromPopup(page: Page): Promise<string> {
  await popupClick(l, page, "stop");
  const idle = await waitForState(l, "the recording to be kept", (s) => s.phase === "idle" && s.lastId !== undefined);
  return (idle as Extract<RecState, { phase: "idle" }>).lastId!;
}

test("the popup records the tab after a countdown on the badge, and Stop keeps a playable WebM in OPFS", async () => {
  await setSettings(l, { countdown: 3, source: "tab", tabAudio: true, microphone: false });
  const page = await contentTab();
  try {
    await popupClick(l, page, "start");
    // The countdown runs on the badge, from 3 down, before anything is recorded.
    const countdown = await waitForState(l, "the countdown", (s) => s.phase === "countdown");
    expect(countdown.phase === "countdown" && countdown.left <= 3).toBe(true);
    expect(await badge(l)).toMatch(/^[123]$/);
    const rec = (await waitForState(l, "three chunks", recordingWith(3))) as Recording;
    expect(rec.source).toBe("tab");
    expect(rec.mic).toBe("off");
    expect(await badge(l)).toMatch(/^0:0\d$/);
    // The popup, opened again, shows the recording with Stop and Discard.
    await clickAction(l, page);
    expect(await inPopup(l, "clock", false)).toMatch(/^00:0\d$/);
    const id = await stopFromPopup(page);
    expect(id).toBe(rec.id);
    expect(await badge(l)).toBe("");
    expect(await waitFor("the offscreen document to close", async () => ((await offscreenCount(l)) === 0 ? true : undefined))).toBe(true);

    const m = await meta(l, id);
    expect(m?.state).toBe("done");
    expect(m?.source).toBe("tab");
    expect(m?.mimeType).toStartWith("video/webm");
    expect(m!.durationMs!).toBeGreaterThan(2500);
    const file = await inspect(await webm(l, id));
    expect(file.mimeType).toStartWith("video/webm");
    expect(file.tracks).toEqual(["audio", "video"]);
    expect(file.duration).toBeGreaterThan(2.5);
    const played = await play(l, id);
    expect(played.error).toBeUndefined();
    expect(played.width).toBeGreaterThan(0);
    expect(played.played).toBeGreaterThan(0);
  } finally {
    await page.close();
  }
});

test("the recording goes on when Chrome stops the service worker, and still finishes correctly", async () => {
  await setSettings(l, { countdown: 0 });
  const page = await contentTab();
  try {
    await popupClick(l, page, "start");
    const before = (await waitForState(l, "two chunks", recordingWith(2))) as Recording;
    const { targetInfos } = (await l.browser.send("Target.getTargets" as never)) as { targetInfos: { targetId: string; type: string; url: string }[] };
    const worker = targetInfos.find((t) => t.type === "service_worker" && t.url.startsWith(`chrome-extension://${l.id}/`));
    expect(worker).toBeDefined();
    // A mark in the worker's globals, which a new instance does not have.
    const marker = () => l.ctx.serviceWorkers()[0]!.evaluate(() => (self as { reelTestMark?: number }).reelTestMark);
    await l.ctx.serviceWorkers()[0]!.evaluate(() => ((self as { reelTestMark?: number }).reelTestMark = 1));
    expect(await marker()).toBe(1);
    // Closing the worker's target terminates it, as Chrome does with an idle worker.
    await l.browser.send("Target.closeTarget" as never, { targetId: worker!.targetId } as never);
    // The offscreen document's next tick starts the worker again, which takes the state up and keeps the badge going.
    await waitFor("a new worker", async () => ((await marker().catch(() => 1)) === undefined ? true : undefined));
    const after = (await waitForState(l, "chunks after the restart", (s) => s.phase === "recording" && s.id === before.id && s.chunks >= before.chunks + 3)) as Recording;
    expect(await badge(l)).toMatch(/^0:\d\d$/);
    const id = await stopFromPopup(page);
    expect(id).toBe(before.id);
    const file = await inspect(await webm(l, id));
    expect(file.tracks).toEqual(["audio", "video"]);
    expect(file.duration).toBeGreaterThanOrEqual(after.chunks - 1);
    expect((await meta(l, id))?.state).toBe("done");
    expect((await play(l, id)).played).toBeGreaterThan(0);
  } finally {
    await page.close();
  }
});

test("Discard can be undone within six seconds; after that the recording is gone", async () => {
  await setSettings(l, { countdown: 0 });
  const page = await contentTab();
  try {
    await popupClick(l, page, "start");
    const first = (await waitForState(l, "two chunks", recordingWith(2))) as Recording;
    await popupClick(l, page, "discard");
    await waitForState(l, "the discard", (s) => s.phase === "discarded");
    expect((await meta(l, first.id))?.state).toBe("discarded");
    // The popup offers Undo while the window lasts.
    await clickInPopup(l, "undo");
    const kept = await waitForState(l, "the undo", (s) => s.phase === "idle");
    expect(kept.phase === "idle" && kept.lastId).toBe(first.id);
    expect((await meta(l, first.id))?.state).toBe("done");
    await closePopup(l);

    await popupClick(l, page, "start");
    const second = (await waitForState(l, "two chunks", recordingWith(2))) as Recording;
    await popupClick(l, page, "discard");
    const discarded = await waitForState(l, "the discard", (s) => s.phase === "discarded");
    expect(discarded.phase === "discarded" && discarded.until - Date.now()).toBeLessThanOrEqual(6000);
    await closePopup(l);
    await waitForState(l, "the undo window to pass", (s) => s.phase === "idle", 15_000);
    const names = await files(l);
    expect(names.filter((n) => n.startsWith(second.id))).toEqual([]);
    expect(names).toContain(`${first.id}.webm`);
  } finally {
    await page.close();
  }
});

test("closing the recorded tab ends the recording as Stop does", async () => {
  await setSettings(l, { countdown: 0 });
  const page = await contentTab();
  await popupClick(l, page, "start");
  const rec = (await waitForState(l, "two chunks", recordingWith(2))) as Recording;
  await page.close();
  const idle = await waitForState(l, "the recording to end", (s) => s.phase === "idle");
  expect(idle.phase === "idle" && idle.lastId).toBe(rec.id);
  expect((await meta(l, rec.id))?.state).toBe("done");
  expect((await inspect(await webm(l, rec.id))).duration).toBeGreaterThan(1);
});

test("without the microphone permission a recording goes on without it, and the popup says so", async () => {
  await setSettings(l, { countdown: 0, source: "tab", microphone: true });
  const page = await contentTab();
  try {
    // The offscreen document cannot ask for the microphone; before the permission page got it, getUserMedia there fails at once.
    expect(await l.ext.evaluate(async () => (await navigator.permissions.query({ name: "microphone" as PermissionName })).state)).toBe("prompt");
    await popupClick(l, page, "start");
    const rec = (await waitForState(l, "two chunks", recordingWith(2))) as Recording;
    expect(rec.mic).toBe("unavailable");
    await clickAction(l, page);
    expect(await inPopup(l, "mic-unavailable", false)).toBe("Recording without the microphone.");
    const id = await stopFromPopup(page);
    expect((await inspect(await webm(l, id))).tracks).toEqual(["audio", "video"]);
  } finally {
    await page.close();
    await setSettings(l, { microphone: false });
  }
});

// A browser of its own: the fake media UI that accepts Chrome's screen picker and grants the microphone breaks tab capture, so these record the screen.
test("the screen through Chrome's picker, with the countdown cancelled first", async () => {
  const f = await fakeUi();
  await setSettings(f, { countdown: 5, source: "screen", tabAudio: false, microphone: false });
  const page = await f.ctx.newPage();
  await page.goto(content.url);
  try {
    await popupClick(f, page, "start");
    await waitForState(f, "the countdown", (s) => s.phase === "countdown");
    expect(await badge(f)).toMatch(/^[1-5]$/);
    // Cancel during the countdown leaves nothing behind.
    const before = await files(f);
    await popupClick(f, page, "cancel");
    await waitForState(f, "the cancel", (s) => s.phase === "idle");
    expect(await files(f)).toEqual(before);
    expect(await badge(f)).toBe("");
    expect(await waitFor("the offscreen document to close", async () => ((await offscreenCount(f)) === 0 ? true : undefined))).toBe(true);

    await setSettings(f, { countdown: 0 });
    await popupClick(f, page, "start");
    const rec = (await waitForState(f, "two chunks", recordingWith(2))) as Recording;
    expect(rec.source).toBe("screen");
    await popupClick(f, page, "stop");
    await waitForState(f, "the recording to be kept", (s) => s.phase === "idle" && s.lastId === rec.id);
    const file = await inspect(await webm(f, rec.id));
    expect(file.tracks).toEqual(["video"]);
    expect(file.duration).toBeGreaterThan(1);
  } finally {
    await page.close();
  }
});

// A browser of its own whose picker shares a tab, as one does when the user picks the picker's tab pane (the only one that works while the system's screen recording permission is off).
test("a tab shared in Chrome's picker for the screen is refused with words of its own, and nothing is kept", async () => {
  const profile = await newProfile();
  const t = await launch(unpacked.ext, profile, { pickTab: "content" });
  try {
    await setSettings(t, { countdown: 0, source: "screen", tabAudio: false, microphone: false });
    const page = await t.ctx.newPage();
    await page.goto(content.url);
    const before = await files(t);
    await popupClick(t, page, "start");
    const s = await waitForState(t, "the refusal", (s) => s.phase === "idle" && s.error !== undefined);
    expect(s).toMatchObject({ phase: "idle", error: { kind: "record", detail: expect.stringMatching(/^WrongSurfaceError/) } });
    expect(await files(t)).toEqual(before);
    expect(await waitFor("the offscreen document to close", async () => ((await offscreenCount(t)) === 0 ? true : undefined))).toBe(true);
    await t.ext.reload();
    await t.ext.locator("main h1").waitFor();
    expect(await t.ext.locator("main").textContent()).toContain("A tab was shared, not a window or the screen.");
  } finally {
    await t.close();
    await rm(profile, { recursive: true, force: true });
  }
});

test("with the microphone allowed, the popup turns it on and a recording mixes it in", async () => {
  const f = await fakeUi();
  await setSettings(f, { countdown: 0, source: "screen", tabAudio: false, microphone: false });
  await f.ext.reload();
  await f.ext.getByTestId("microphone").click();
  await f.ext.locator('[data-testid="microphone"][aria-checked="true"]').waitFor();
  const settings = (await f.ext.evaluate(async () => (await chrome.storage.local.get("settings.v1"))["settings.v1"])) as { microphone?: boolean };
  expect(settings.microphone).toBe(true);
  const perm = await f.ctx.newPage();
  await perm.goto(`chrome-extension://${f.id}/src/permission/index.html`);
  expect(await perm.locator("h1").textContent()).toBe("Allow the microphone");
  await perm.locator('[data-state="granted"]').waitFor();
  await perm.close();

  const page = await f.ctx.newPage();
  await page.goto(content.url);
  try {
    await popupClick(f, page, "start");
    const rec = (await waitForState(f, "two chunks", recordingWith(2))) as Recording;
    expect(rec.mic).toBe("on");
    await popupClick(f, page, "stop");
    await waitForState(f, "the recording to be kept", (s) => s.phase === "idle" && s.lastId === rec.id);
    // The screen brings no sound here (system audio is off), so the audio track is the microphone's.
    expect((await inspect(await webm(f, rec.id))).tracks).toEqual(["audio", "video"]);
  } finally {
    await page.close();
  }
});

test("Stop after the offscreen document died ends at idle, and its cut-off recording can be discarded with Undo", async () => {
  await setSettings(l, { countdown: 0, source: "tab" });
  const page = await contentTab();
  try {
    await popupClick(l, page, "start");
    const rec = (await waitForState(l, "two chunks", recordingWith(2))) as Recording;
    const { targetInfos } = (await l.browser.send("Target.getTargets" as never)) as { targetInfos: { targetId: string; url: string }[] };
    const doc = targetInfos.find((t) => t.url.startsWith(`chrome-extension://${l.id}/src/offscreen/`));
    expect(doc).toBeDefined();
    // The document goes without a word to the worker, as when its renderer crashes; the mirror still says recording.
    await l.browser.send("Target.closeTarget" as never, { targetId: doc!.targetId } as never);
    await waitFor("the offscreen document to go", async () => ((await offscreenCount(l)) === 0 ? true : undefined));
    expect((await state(l)).phase).toBe("recording");
    await popupClick(l, page, "stop");
    const idle = await waitForState(l, "idle", (s) => s.phase === "idle");
    expect(idle.phase === "idle" && idle.lastId).toBeFalsy();
    expect(await badge(l)).toBe("");
    expect((await meta(l, rec.id))?.state).toBe("recording");
    await closePopup(l);

    // The popup offers the cut-off recording; Discard can be undone, and once the window has passed it is gone.
    const popup = await l.ctx.newPage();
    await popup.goto(`chrome-extension://${l.id}/src/popup/index.html`);
    await popup.getByTestId("forget").click();
    await popup.getByTestId("forgotten").waitFor();
    expect(await popup.getByTestId("interrupted").count()).toBe(0);
    expect((await meta(l, rec.id))?.state).toBe("discarded");
    await popup.getByTestId("unforget").click();
    await popup.getByTestId("interrupted").waitFor();
    expect((await meta(l, rec.id))?.state).toBe("recording");
    await popup.getByTestId("forget").click();
    await popup.getByTestId("forgotten").waitFor();
    await popup.getByTestId("forgotten").waitFor({ state: "detached", timeout: 15_000 });
    await waitFor("the files to go", async () => ((await files(l)).some((n) => n.startsWith(rec.id)) ? undefined : true));
    await popup.close();
  } finally {
    await page.close();
  }
});

test("a recording cut off by a crash is offered for recovery on the next popup, and recovered", async () => {
  await setSettings(l, { countdown: 0, source: "tab" });
  const page = await contentTab();
  await popupClick(l, page, "start");
  const rec = (await waitForState(l, "four chunks", recordingWith(4))) as Recording;
  // Browser.crash ends the browser process as a crash would, without closing any file.
  await l.browser.send("Browser.crash" as never).catch(() => undefined);
  await l.ctx.close().catch(() => undefined);

  l = await launch(unpacked.ext, profile);
  // storage.session went with the browser: nothing is recording.
  expect((await state(l)).phase).toBe("idle");
  expect((await meta(l, rec.id))?.state).toBe("recording");
  const popup = await l.ctx.newPage();
  await popup.goto(`chrome-extension://${l.id}/src/popup/index.html`);
  await popup.getByTestId("interrupted").waitFor();
  expect(await popup.getByTestId("interrupted").textContent()).toMatch(/^A recording was interrupted after 00:0\d\./);
  await popup.getByTestId("recover").click();
  await popup.getByTestId("interrupted").waitFor({ state: "detached" });
  const m = await meta(l, rec.id);
  expect(m?.state).toBe("done");
  expect(m?.recovered).toBe(true);
  const file = await inspect(await webm(l, rec.id));
  expect(file.tracks).toEqual(["audio", "video"]);
  expect(file.duration).toBeGreaterThanOrEqual(rec.chunks - 1);
  expect((await play(l, rec.id)).played).toBeGreaterThan(0);
  // Once recovered, it is not offered again.
  await popup.reload();
  await popup.locator("main h1").waitFor();
  await sleep(300);
  expect(await popup.getByTestId("interrupted").count()).toBe(0);
  await popup.close();
});
