// The probes that need a real window (SPIKE_HEADED=1, CI): the shortcut pressed through the operating system, and the pickers getDisplayMedia and desktopCapture put up when nothing accepts them, with a screenshot of each.

import { afterEach, expect, test } from "bun:test";
import { launch, osShortcut, probeResult, save, screenshot, serveContent, sleep, variant, type Launched } from "./harness";

const HEADED = process.env.SPIKE_HEADED === "1";
let l: Launched | undefined;

afterEach(async () => {
  await l?.close();
  l = undefined;
});

test.skipIf(!HEADED)("shortcut: Alt+Shift+E from the keyboard starts a tab capture", async () => {
  const content = serveContent();
  try {
    l = await launch({ headed: true });
    const page = await l.ctx.newPage();
    await page.goto(content.url);
    await page.bringToFront();
    await sleep(1000);
    const injected = await osShortcut("content");
    const started = (await probeResult(l, "tab-command", 10_000)) ?? null;
    if (started?.ok) await l.probe.evaluate(() => window.spike.send({ type: "offscreen-request", request: { type: "stop" } }));
    await save("shortcut-os", { injected, started });
    // CI presses keys reliably on Linux under Xvfb; Windows and macOS runners record what happened.
    if (process.platform === "linux") expect(started?.ok).toBe(true);
  } finally {
    content.stop();
  }
});

test.skipIf(!HEADED)("getDisplayMedia in the offscreen document puts up Chrome's picker without a user gesture", async () => {
  l = await launch({ headed: true });
  const request = l.probe.evaluate(() => window.spike.send({ type: "offscreen-request", request: { type: "start-display", name: "display", waitMs: 6000 } }));
  await sleep(3000);
  const shot = await screenshot("display-picker");
  const result = await request;
  await save("display-picker", { result, shot });
  expect(result.pending).toBe(true);
});

test.skipIf(!HEADED)("desktopCapture's chooser from the worker", async () => {
  const ext = await variant("desktop", (m) => {
    m.permissions = [...m.permissions, "desktopCapture"];
    delete m.optional_permissions;
  });
  l = await launch({ ext, headed: true });
  const withoutTab = await l.probe.evaluate(() => window.spike.send({ type: "desktop", withTab: false, waitMs: 4000 }));
  const request = l.probe.evaluate(() => window.spike.send({ type: "desktop", withTab: true, waitMs: 6000 }));
  await sleep(3000);
  const shot = await screenshot("desktop-chooser");
  const withTab = await request;
  await save("desktop-chooser", { withoutTab, withTab, shot });
  expect(withTab.pending).toBe(true);
});
