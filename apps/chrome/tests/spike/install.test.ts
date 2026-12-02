// Spike question 6 (#41): the install warnings Chrome shows for the v1 permissions, from Chrome's own permission messages (management.getPermissionWarningsByManifest, which needs no permission), and whether the suggested Alt+Shift+E is bound on install.

import { afterAll, beforeAll, expect, test } from "bun:test";
import { launch, manifest, save, type Launched } from "./harness";

let l: Launched;

beforeAll(async () => {
  l = await launch();
});

afterAll(async () => {
  await l?.close();
});

const V1 = ["offscreen", "tabCapture", "activeTab", "storage", "unlimitedStorage", "downloads"];

test("install warnings", async () => {
  const base = { manifest_version: 3, name: "x", version: "1" };
  const single: Record<string, string[]> = {};
  for (const p of [...V1, "desktopCapture"]) single[p] = await l.probe.evaluate((m) => window.spike.warnings(m), { ...base, permissions: [p] });
  const v1 = await l.probe.evaluate((m) => window.spike.warnings(m), { ...base, permissions: V1 });
  const v1WithDesktop = await l.probe.evaluate((m) => window.spike.warnings(m), { ...base, permissions: [...V1, "desktopCapture"] });
  await save("warnings", { single, v1, v1WithDesktop });
  expect(single.tabCapture!.length).toBe(1);
  for (const p of ["offscreen", "activeTab", "storage", "unlimitedStorage"]) expect(single[p]).toEqual([]);
});

test("the suggested shortcut is bound on install", async () => {
  const commands = await l.probe.evaluate(() => window.spike.commands());
  const suggested = ((await manifest()).commands as Record<string, { suggested_key: { default: string } }>)["toggle-recording"]!.suggested_key.default;
  await save("commands", { suggested, commands });
  expect(suggested).toBe("Alt+Shift+E");
  // Shown as ⌥⇧E on macOS and Alt+Shift+E elsewhere.
  expect(commands.find((c) => c.name === "toggle-recording")?.shortcut).toBe(process.platform === "darwin" ? "⌥⇧E" : "Alt+Shift+E");
});
