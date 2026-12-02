// Spike question 4 (#41): what a browser crash leaves of a recording appended to OPFS one chunk a second, with each of the two writers, and whether unlimitedStorage changes the OPFS quota.

import { afterEach, expect, test } from "bun:test";
import { mkdtemp, rm, statfs } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { clickAction, launch, save, serveContent, variant, waitFor, type Launched } from "./harness";

let l: Launched | undefined;

afterEach(async () => {
  await l?.close();
  l = undefined;
});

test("unlimitedStorage and the OPFS quota", async () => {
  l = await launch();
  const withPermission = await l.probe.evaluate(() => window.spike.estimate());
  await l.close();
  const ext = await variant("limited", (m) => {
    m.permissions = m.permissions.filter((p) => p !== "unlimitedStorage");
  });
  l = await launch({ ext });
  const without = await l.probe.evaluate(() => window.spike.estimate());
  const disk = await statfs(tmpdir());
  await save("quota", { withUnlimitedStorage: withPermission, withoutUnlimitedStorage: without, diskBytes: disk.blocks * disk.bsize, diskFreeBytes: disk.bavail * disk.bsize });
  // Without it Chrome reports a static quota, usage plus 10 GiB, whatever the disk (QuotaManagerImpl::GetUsageAndReportedQuotaWithBreakdown); with it the real capacity, the free disk less Chrome's reserve, and its storage is never chosen for eviction (QuotaDatabase::GetBucketsForEviction skips unlimited origins).
  expect(without.quota! - without.usage!).toBe(10 * 2 ** 30);
  expect(withPermission.quota! - withPermission.usage!).not.toBe(10 * 2 ** 30);
});

for (const writer of ["writable", "sync"] as const) {
  test(`a crash during recording, ${writer} writer`, async () => {
    const profile = await mkdtemp(join(tmpdir(), `reel-spike-crash-${writer}-`));
    const content = serveContent();
    try {
      l = await launch({ userDataDir: profile });
      await l.probe.evaluate((w) => window.spike.setLocal({ writer: w }), writer);
      const page = await l.ctx.newPage();
      await page.goto(content.url);
      await clickAction(l, page);
      type Tick = { chunks: number; bytes: number };
      const tick = await waitFor(async () => {
        const t = (await l!.probe.evaluate(() => window.spike.session())).tick as Tick | undefined;
        return t && t.chunks >= 4 ? t : undefined;
      }, 20_000);
      // Browser.crash ends the browser process as a crash would, without closing any file.
      await l.browser.send("Browser.crash" as never).catch(() => undefined);
      await l.ctx.close().catch(() => undefined);
      l = await launch({ userDataDir: profile });
      const files = await l.probe.evaluate(() => window.spike.opfs());
      const bytes = files["tab-action.webm"] ?? null;
      const readable = bytes
        ? await l.probe.evaluate(() => window.spike.inspect("recordings/tab-action.webm").then((r) => ({ ok: true, duration: r.duration, tracks: r.tracks.length }), (e) => ({ ok: false, error: String(e) })))
        : null;
      await save(`crash-${writer}`, { tick, afterRestart: { files, readable } });
      expect(tick?.chunks).toBeGreaterThanOrEqual(4);
      if (writer === "sync") {
        // Every chunk recorded before the crash survives; another may have landed after the tick was read.
        expect(bytes).toBeGreaterThanOrEqual(tick!.bytes);
        expect(readable?.ok).toBe(true);
        expect((readable as { duration?: number } | null)?.duration ?? 0).toBeGreaterThanOrEqual(tick!.chunks - 1);
      } else {
        // The writable stream's swap file never became the file.
        expect(bytes ?? 0).toBe(0);
      }
    } finally {
      await l?.close();
      l = undefined;
      content.stop();
      await rm(profile, { recursive: true, force: true });
    }
  });
}
