// Spike questions 2 and 3 (#41): how the offscreen document gets a window or screen (getDisplayMedia there, or desktopCapture's chooser from the worker), and whether a microphone permission granted to the extension's origin is usable in the offscreen document.

import { afterEach, expect, test } from "bun:test";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { launch, save, variant, type Launched } from "./harness";

let l: Launched | undefined;

afterEach(async () => {
  await l?.close();
  l = undefined;
});

const stop = (x: Launched) => x.probe.evaluate(() => window.spike.send({ type: "offscreen-request", request: { type: "stop" } }));

test("getDisplayMedia in the offscreen document, without a user gesture, with the picker auto-accepted", async () => {
  l = await launch({ fakeUi: true, args: ["--auto-select-desktop-capture-source=Entire screen"] });
  const result = await l.probe.evaluate(() =>
    window.spike.send({ type: "offscreen-request", request: { type: "start-display", name: "display", waitMs: 8000 } }),
  );
  if (result.ok) await stop(l);
  await save("display-auto", result);
  expect(result.ok).toBe(true);
  expect(result.videoTracks).toBe(1);
});

test("desktopCapture: chooseDesktopMedia in the worker, the ID consumed in the offscreen document", async () => {
  const ext = await variant("desktop", (m) => {
    m.permissions = [...m.permissions, "desktopCapture"];
    delete m.optional_permissions;
  });
  l = await launch({ ext, fakeUi: true, args: ["--auto-select-desktop-capture-source=Entire screen"] });
  // Without a target tab the chooser fails at once; with one it is covered by headed.test.ts, since the auto-accepted chooser behaves differently per platform (AbortError on macOS and Windows, still pending on Linux).
  const withoutTab = await l.probe.evaluate(() => window.spike.send({ type: "desktop", withTab: false }));
  if (withoutTab.ok) await stop(l);
  await save("desktop-capture", { withoutTab });
  expect(withoutTab.ok).toBe(false);
  expect(withoutTab.error).toContain("chooser cancelled");
});

test("microphone: denied in the offscreen document until the extension's origin holds the permission", async () => {
  const profile = await mkdtemp(join(tmpdir(), "reel-spike-mic-"));
  try {
    l = await launch({ userDataDir: profile });
    const id = l.id;
    const mic = (x: Launched) => x.probe.evaluate(() => window.spike.send({ type: "offscreen-request", request: { type: "mic", waitMs: 4000 } }));
    const before = await mic(l);
    await l.close();
    // What the permission page's prompt stores when the user answers it: a microphone exception for the extension's origin in the profile's content settings (1 allows, 2 blocks). CDP refuses to grant permissions to chrome-extension:// origins.
    const answer = async (setting: 1 | 2) => {
      const file = join(profile, "Default", "Preferences");
      const prefs = JSON.parse(await readFile(file, "utf8"));
      prefs.profile ??= {};
      prefs.profile.content_settings ??= {};
      prefs.profile.content_settings.exceptions ??= {};
      prefs.profile.content_settings.exceptions.media_stream_mic = { [`chrome-extension://${id},*`]: { last_modified: "13370000000000000", setting } };
      await writeFile(file, JSON.stringify(prefs));
    };
    await answer(1);
    l = await launch({ userDataDir: profile });
    const granted = await mic(l);
    await l.close();
    await answer(2);
    l = await launch({ userDataDir: profile });
    const denied = await mic(l);
    await save("mic", { before, granted, denied });
    expect(l.id).toBe(id);
    expect(before.ok).toBe(false);
    expect(granted.ok).toBe(true);
    expect(granted.permission).toBe("granted");
    expect(denied.ok).toBe(false);
    expect(denied.permission).toBe("denied");
  } finally {
    await l?.close();
    l = undefined;
    await rm(profile, { recursive: true, force: true });
  }
});
