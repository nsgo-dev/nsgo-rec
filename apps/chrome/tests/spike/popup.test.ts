// Spike question 1 (#41), with a popup: the action opens the popup instead of firing action.onClicked, and its Start asks the worker to capture the active tab.

import { afterAll, beforeAll, expect, test } from "bun:test";
import { clickAction, launch, probeResult, save, serveContent, variant } from "./harness";

const HEADED = process.env.SPIKE_HEADED === "1";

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
  const p = await launch({ ext, headed: HEADED });
  console.log("popup: launched");
  try {
    const page = await p.ctx.newPage();
    await page.goto(content.url);
    await page.bringToFront();
    await clickAction(p, page);
    console.log("popup: action clicked");
    // Playwright does not attach to action popups; the probe page reaches the popup's window through chrome.extension.getViews and runs its Start there.
    // The popup's Start does not wait for the answer, as the popup may close before it comes; the worker records the outcome.
    const sent = await p.probe.evaluate(async () => {
      let popup: Window | undefined;
      for (let i = 0; i < 50 && !popup?.spike; i++) {
        popup = chrome.extension.getViews({ type: "popup" })[0];
        await new Promise((r) => setTimeout(r, 200));
      }
      if (!popup?.spike) return { ok: false, error: "no popup" };
      const [tab] = await popup.chrome.tabs.query({ active: true, lastFocusedWindow: true });
      if (tab?.id === undefined) return { ok: false, error: "no active tab" };
      void popup.chrome.runtime.sendMessage({ target: "background", type: "capture-tab", tabId: tab.id, trigger: "popup" }).catch(() => undefined);
      return { ok: true, tabUrl: tab.url ?? null };
    });
    const started = (await probeResult(p, "tab-popup", 20_000)) ?? { ok: false, error: "the worker recorded nothing" };
    if (started.ok) await p.probe.evaluate(() => window.spike.send({ type: "offscreen-request", request: { type: "stop" } }));
    await save(HEADED ? "tab-popup-headed" : "tab-popup", { sent, started });
    expect(started.ok).toBe(true);
    expect(started.audioTracks).toBe(1);
  } finally {
    await p.close();
  }
});
