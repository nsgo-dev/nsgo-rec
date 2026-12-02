// Spike question 1 (#41), with a popup: the action opens the popup instead of firing action.onClicked, and its Start asks the worker to capture the active tab.

import { afterAll, beforeAll, expect, test } from "bun:test";
import { clickAction, launch, save, serveContent, variant } from "./harness";

let content: ReturnType<typeof serveContent>;

beforeAll(() => {
  content = serveContent();
});

afterAll(() => {
  content?.stop();
});

test("popup: the action opens a popup whose Start captures the active tab", async () => {
  const ext = await variant("popup", (m) => {
    m.action = { default_title: "Reel spike", default_popup: "probe.html" };
  });
  console.log("popup: launching");
  const p = await launch({ ext });
  console.log("popup: launched");
  try {
    const page = await p.ctx.newPage();
    await page.goto(content.url);
    await page.bringToFront();
    await clickAction(p, page);
    console.log("popup: action clicked");
    // Playwright does not attach to action popups; the probe page reaches the popup's window through chrome.extension.getViews and runs its Start there.
    const started = await p.probe.evaluate(async () => {
      let popup: Window | undefined;
      for (let i = 0; i < 50 && !popup?.spike; i++) {
        popup = chrome.extension.getViews({ type: "popup" })[0];
        await new Promise((r) => setTimeout(r, 200));
      }
      if (!popup?.spike) return { ok: false, error: "no popup" };
      const [tab] = await popup.chrome.tabs.query({ active: true, lastFocusedWindow: true });
      if (tab?.id === undefined) return { ok: false, error: "no active tab" };
      return Promise.race([popup.spike.send({ type: "capture-tab", tabId: tab.id, trigger: "popup" }), new Promise<{ ok: boolean; error: string }>((r) => setTimeout(() => r({ ok: false, error: "no answer in 20 s" }), 20_000))]);
    });
    if (started.ok) await p.probe.evaluate(() => window.spike.send({ type: "offscreen-request", request: { type: "stop" } }));
    await save("tab-popup", started);
    expect(started.ok).toBe(true);
    expect(started.audioTracks).toBe(1);
  } finally {
    await p.close();
  }
});
