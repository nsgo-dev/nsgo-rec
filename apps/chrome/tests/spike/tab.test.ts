// Spike questions 1 and 4 (#41): tab capture started from the toolbar action and from the shortcut, through the service worker into the offscreen document, with the tab's audio played back, and 1-second chunks appended to OPFS.

import { afterAll, beforeAll, expect, test } from "bun:test";
import { clickAction, launch, probeResult, save, serveContent, sleep, variant, type Launched } from "./harness";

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

test("toolbar action: tabCapture stream ID in the worker, capture with tab audio in the offscreen document, chunks in OPFS", async () => {
  const page = await l.ctx.newPage();
  await page.goto(content.url);
  await sleep(500);
  await clickAction(l, page);
  const started = await probeResult(l, "tab-action");
  await sleep(3500);
  const tick = (await l.probe.evaluate(() => window.spike.session())).tick as { chunks: number };
  const stopped = await l.probe.evaluate(() => window.spike.send({ type: "offscreen-request", request: { type: "stop" } }));
  const file = await l.probe.evaluate(() => window.spike.inspect("recordings/tab-action.webm"));
  const contexts = await l.probe.evaluate(async () => {
    await window.spike.send({ type: "close-offscreen" });
    return (await chrome.runtime.getContexts({ contextTypes: [chrome.runtime.ContextType.OFFSCREEN_DOCUMENT] })).length;
  });
  await save("tab-action", { started, tick, stopped, file, offscreenAfterClose: contexts });
  await page.close();

  expect(started?.ok).toBe(true);
  expect(started?.videoTracks).toBe(1);
  expect(started?.audioTracks).toBe(1);
  // The tone reaches the offscreen document, and the AudioContext that plays it back runs without a user gesture there.
  expect(started?.audioPeak as number).toBeGreaterThan(0.05);
  expect(started?.audioContextState).toBe("running");
  expect(tick.chunks).toBeGreaterThanOrEqual(2);
  expect(stopped.ok).toBe(true);
  expect(file.metadataDuration).toBeNull();
  expect(file.duration).toBeGreaterThan(2.5);
  expect(file.tracks.map((t) => t.type).sort()).toEqual(["audio", "video"]);
  expect(contexts).toBe(0);
});

test("popup: the action opens a popup whose Start captures the active tab", async () => {
  const ext = await variant("popup", (m) => {
    m.action = { default_title: "Reel spike", default_popup: "probe.html" };
  });
  const p = await launch({ ext });
  try {
    const page = await p.ctx.newPage();
    await page.goto(content.url);
    await page.bringToFront();
    await clickAction(p, page);
    // Playwright does not attach to action popups; the probe page reaches the popup's window through chrome.extension.getViews and runs its Start there.
    const started = await p.probe.evaluate(async () => {
      let popup: Window | undefined;
      for (let i = 0; i < 50 && !popup?.spike; i++) {
        popup = chrome.extension.getViews({ type: "popup" })[0];
        await new Promise((r) => setTimeout(r, 200));
      }
      if (!popup?.spike) return { ok: false, error: "no popup" };
      const [tab] = await popup.chrome.tabs.query({ active: true, lastFocusedWindow: true });
      return popup.spike.send({ type: "capture-tab", tabId: tab!.id, trigger: "popup" });
    });
    if (started.ok) await p.probe.evaluate(() => window.spike.send({ type: "offscreen-request", request: { type: "stop" } }));
    await save("tab-popup", started);
    expect(started.ok).toBe(true);
    expect(started.audioTracks).toBe(1);
  } finally {
    await p.close();
  }
});

test("without an invocation, tabCapture refuses the tab", async () => {
  const page = await l.ctx.newPage();
  await page.goto(content.url);
  const tabId = await l.probe.evaluate(async (url) => (await chrome.tabs.query({ url })).at(0)?.id, content.url);
  const result = await l.probe.evaluate(async (targetTabId) => {
    try {
      await chrome.tabCapture.getMediaStreamId({ targetTabId });
      return { ok: true };
    } catch (e) {
      return { ok: false, error: String(e) };
    }
  }, tabId!);
  await save("tab-uninvoked", result);
  await page.close();
  expect(result.ok).toBe(false);
});

test("shortcut: Alt+Shift+E is bound, and CDP's synthetic keys do not fire it", async () => {
  const page = await l.ctx.newPage();
  await page.goto(content.url);
  await page.bringToFront();
  // CDP's keys go to the page, not to the browser's accelerators; tests/spike/headed.test.ts presses the shortcut through the operating system.
  await page.keyboard.press("Alt+Shift+KeyE");
  const viaCdp = (await probeResult(l, "tab-command", 3000)) ?? null;
  const commands = await l.probe.evaluate(() => window.spike.commands());
  await save("tab-command-cdp", { viaCdp, commands });
  await page.close();
  expect(commands.find((c) => c.name === "toggle-recording")?.shortcut).toBeTruthy();
  expect(viaCdp).toBeNull();
});
