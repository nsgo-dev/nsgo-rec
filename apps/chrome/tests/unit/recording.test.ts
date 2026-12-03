// The recording's pure parts: settings, times, the state mirror and badge, which recordings are recovered or cleaned up, the free-space check and the recording type.
import { expect, test } from "bun:test";
import { enoughSpace, MIN_FREE_BYTES } from "../../src/background/space";
import { TAB_MAX_EDGE, tabVideoBounds, type TabVideoBounds } from "../../src/offscreen/capture";
import { MIME_TYPES, pickMimeType, recorderOptions } from "../../src/offscreen/recorder";
import { interruptedMs, list, newId, recoverable, STALE_MS, toClean, type Entry, type Meta } from "../../src/shared/recordings";
import { defaults, normalize, VIDEO_BITS } from "../../src/shared/settings";
import { activeId, badgeText, isActive, parseState, UNDO_MS, type RecState } from "../../src/shared/state";
import { badgeClock, clock } from "../../src/shared/time";

test("settings default to desktop Reel's countdown and GIF options, a tab with its sound, and WebM", () => {
  expect(defaults()).toEqual({ countdown: 3, lastCountdown: 0, source: "tab", tabAudio: true, microphone: false, format: "webm", gifFPS: 15, gifScale: 50, bitrate: "standard", language: "" });
  expect(normalize(undefined)).toEqual(defaults());
  expect(normalize("nonsense")).toEqual(defaults());
  expect(normalize([1, 2])).toEqual(defaults());
});

test("settings keep the choices offered and replace the rest", () => {
  const all = { countdown: 5, lastCountdown: 3, source: "screen", tabAudio: false, microphone: true, format: "gif", gifFPS: 24, gifScale: 25, bitrate: "high", language: "pt-BR" };
  expect(normalize(all)).toEqual(all as never);
  expect(normalize({ countdown: 0 }).countdown).toBe(0);
  // Only desktop Reel's countdowns, 0, 3 and 5.
  expect(normalize({ countdown: 4 }).countdown).toBe(3);
  expect(normalize({ countdown: "5" }).countdown).toBe(3);
  expect(normalize({ lastCountdown: 7 }).lastCountdown).toBe(0);
  expect(normalize({ source: "region" }).source).toBe("tab");
  expect(normalize({ tabAudio: "yes", microphone: 1 })).toMatchObject({ tabAudio: true, microphone: false });
  // Only desktop Reel's GIF choices, and the extension's three formats.
  expect(normalize({ format: "mov", gifFPS: 30, gifScale: 60 })).toMatchObject({ format: "webm", gifFPS: 15, gifScale: 50 });
  expect(normalize({ format: "mp4", gifFPS: "10" })).toMatchObject({ format: "mp4", gifFPS: 15 });
  // Only the two bitrate tiers, and the 16 languages by their tags or "" for Chrome's, as desktop Reel's language.
  expect(normalize({ bitrate: "ultra", language: "pt-br" })).toMatchObject({ bitrate: "standard", language: "" });
  expect(normalize({ bitrate: "high", language: "zh-Hant" })).toMatchObject({ bitrate: "high", language: "zh-Hant" });
});

test("the bitrate tiers ask MediaRecorder for Chrome's default and a higher video bitrate", () => {
  expect(VIDEO_BITS).toEqual({ standard: 2_500_000, high: 8_000_000 });
  expect(recorderOptions("video/webm;codecs=vp9,opus", VIDEO_BITS.high)).toEqual({ mimeType: "video/webm;codecs=vp9,opus", videoBitsPerSecond: 8_000_000 });
  expect(recorderOptions("", VIDEO_BITS.standard)).toEqual({ videoBitsPerSecond: 2_500_000 });
});

test("settings keep keys this version does not know, such as desktop Reel's or a newer extension's", () => {
  expect(normalize({ fps: 60, zoomScale: 150, countdown: 0 })).toMatchObject({ fps: 60, zoomScale: 150, countdown: 0 });
});

test("clock is desktop Reel's mm:ss, h:mm:ss from an hour", () => {
  expect(clock(0)).toBe("00:00");
  expect(clock(-500)).toBe("00:00");
  expect(clock(999)).toBe("00:00");
  expect(clock(65_000)).toBe("01:05");
  expect(clock(3_599_999)).toBe("59:59");
  expect(clock(3_600_000)).toBe("1:00:00");
  expect(clock(3_725_000)).toBe("1:02:05");
});

test("the badge clock fits four characters", () => {
  expect(badgeClock(0)).toBe("0:00");
  expect(badgeClock(7_400)).toBe("0:07");
  expect(badgeClock(599_999)).toBe("9:59");
  expect(badgeClock(600_000)).toBe("10m");
  expect(badgeClock(5_999_999)).toBe("99m");
  expect(badgeClock(6_000_000)).toBe("1h");
  expect(badgeClock(36_000_000)).toBe("10h");
});

const recording: RecState = { phase: "recording", id: "r", source: "tab", startedAt: 0, elapsedMs: 75_000, chunks: 75, bytes: 1, mic: "off" };

test("the badge shows the countdown's seconds and the recording's time, nothing otherwise", () => {
  expect(badgeText({ phase: "countdown", id: "r", source: "tab", left: 3 })).toBe("3");
  expect(badgeText(recording)).toBe("1:15");
  for (const s of [{ phase: "idle" }, { phase: "starting", id: "r", source: "screen" }, { phase: "finalizing", id: "r" }, { phase: "discarded", id: "r", until: 1, durationMs: 1 }] as RecState[]) expect(badgeText(s)).toBe("");
});

test("active phases hold a stream; every phase but idle names its recording", () => {
  expect(isActive({ phase: "idle" })).toBe(false);
  expect(isActive({ phase: "discarded", id: "r", until: 1, durationMs: 1 })).toBe(false);
  expect(isActive({ phase: "starting", id: "r", source: "tab" })).toBe(true);
  expect(isActive({ phase: "countdown", id: "r", source: "tab", left: 1 })).toBe(true);
  expect(isActive(recording)).toBe(true);
  expect(isActive({ phase: "finalizing", id: "r" })).toBe(true);
  expect(activeId({ phase: "idle", lastId: "x" })).toBeUndefined();
  expect(activeId({ phase: "discarded", id: "d", until: 1, durationMs: 1 })).toBe("d");
  expect(activeId(recording)).toBe("r");
});

test("a missing or broken mirror reads as idle", () => {
  expect(parseState(undefined)).toEqual({ phase: "idle" });
  expect(parseState("recording")).toEqual({ phase: "idle" });
  expect(parseState({ id: "r" })).toEqual({ phase: "idle" });
  expect(parseState(recording)).toEqual(recording);
});

test("Undo lasts desktop Reel's six seconds", () => {
  expect(UNDO_MS).toBe(6000);
});

test("recording ids sort by their start and do not repeat", () => {
  const a = newId(1_000);
  const b = newId(2_000);
  expect(a).toMatch(/^1000-[0-9a-f]{6}$/);
  expect([b, a].sort()).toEqual([a, b]);
  expect(new Set(Array.from({ length: 50 }, () => newId(5))).size).toBe(50);
});

const now = 1_800_000_000_000;
const meta = (id: string, state: Meta["state"], extra: Partial<Meta> = {}): Meta => ({ id, createdAt: now - 60_000, source: "tab", mimeType: "video/webm", state, ...extra });
const entry = (id: string, m: Meta | undefined, size: number, lastModified = now): Entry => ({ id, ...(m ? { meta: m } : {}), size, lastModified });

test("a recording still marked recording, not the running one and not empty, is recoverable", () => {
  const entries = [
    entry("cut", meta("cut", "recording"), 1000),
    entry("running", meta("running", "recording"), 1000),
    entry("empty", meta("empty", "recording"), 0),
    entry("done", meta("done", "done"), 1000),
    entry("discarded", meta("discarded", "discarded", { discardedAt: now }), 1000),
    // Cut off before its Meta was written.
    entry("nometa", undefined, 1000),
  ];
  expect(recoverable(entries, "running").map((e) => e.id)).toEqual(["cut", "nometa"]);
  expect(recoverable(entries).map((e) => e.id)).toEqual(["cut", "running", "nometa"]);
});

test("a cut-off recording ran from its start to its last write", () => {
  expect(interruptedMs(entry("cut", meta("cut", "recording"), 1, now))).toBe(60_000);
  expect(interruptedMs(entry(`${now - 5000}-abcdef`, undefined, 1, now))).toBe(5000);
  expect(interruptedMs(entry("odd", undefined, 1, now))).toBe(0);
  // Discarding rewrites the Meta, which must not lengthen the recording shown by Undo.
  expect(interruptedMs(entry("cut", { ...meta("cut", "recording"), durationMs: 42_000 }, 1, now))).toBe(42_000);
});

test("cleanup takes what is a day old and the discarded past their Undo window, never the active recording", () => {
  const entries = [
    entry("fresh", meta("fresh", "done"), 1, now - STALE_MS + 1000),
    entry("stale", meta("stale", "done"), 1, now - STALE_MS - 1),
    entry("stale-cut", meta("stale-cut", "recording"), 1, now - STALE_MS - 1),
    entry("undo-open", meta("undo-open", "discarded", { discardedAt: now - UNDO_MS + 100 }), 1),
    entry("undo-over", meta("undo-over", "discarded", { discardedAt: now - UNDO_MS }), 1),
    entry("active", meta("active", "discarded", { discardedAt: now - 60_000 }), 1, now - STALE_MS - 1),
  ];
  expect(toClean(entries, now, "active").sort()).toEqual(["stale", "stale-cut", "undo-over"]);
});

// A recordings directory of files whose text reads fail the first `fails` times, as a File taken before another page replaced the file does (NotReadableError).
function fakeDir(files: Record<string, { text: string; size?: number; fails?: number }>): FileSystemDirectoryHandle {
  const handle = (name: string) => {
    const f = files[name]!;
    return {
      kind: "file",
      getFile: async () => ({
        size: f.size ?? f.text.length,
        lastModified: now,
        text: async () => {
          if ((f.fails ?? 0) > 0) {
            f.fails!--;
            throw new DOMException("the file changed", "NotReadableError");
          }
          return f.text;
        },
      }),
    };
  };
  return {
    async *[Symbol.asyncIterator]() {
      for (const name of Object.keys(files)) yield [name, handle(name)];
    },
    getFileHandle: async (name: string) => handle(name),
  } as unknown as FileSystemDirectoryHandle;
}

test("a Meta replaced while it is listed is read again, and one still unreadable is neither recovered nor cleaned up", async () => {
  const done = JSON.stringify(meta("kept", "done"));
  const once = await list(fakeDir({ "kept.webm": { text: "", size: 1000 }, "kept.json": { text: done, fails: 1 } }));
  expect(once).toEqual([{ id: "kept", meta: meta("kept", "done"), size: 1000, lastModified: now }]);
  expect(recoverable(once)).toEqual([]);

  const never = await list(fakeDir({ "kept.webm": { text: "", size: 1000 }, "kept.json": { text: done, fails: 2 } }));
  expect(never).toEqual([{ id: "kept", metaUnreadable: true, size: 1000, lastModified: now }]);
  expect(recoverable(never)).toEqual([]);
  expect(toClean(never.map((e) => ({ ...e, lastModified: now - STALE_MS - 1 })), now)).toEqual([]);

  // A Meta that reads but does not parse is one cut off while it was written: the recording is offered for recovery.
  const torn = await list(fakeDir({ "cut.webm": { text: "", size: 1000 }, "cut.json": { text: "{" } }));
  expect(recoverable(torn).map((e) => e.id)).toEqual(["cut"]);
});

test("a recording starts only with room for a few minutes of it", () => {
  expect(enoughSpace({ quota: MIN_FREE_BYTES + 10, usage: 10 })).toBe(true);
  expect(enoughSpace({ quota: MIN_FREE_BYTES + 10, usage: 11 })).toBe(false);
  expect(enoughSpace({})).toBe(false);
});

test("the recording type is the first WebM the browser records", () => {
  expect(pickMimeType(() => true)).toBe("video/webm;codecs=vp9,opus");
  expect(pickMimeType((t) => t !== MIME_TYPES[0])).toBe("video/webm;codecs=vp8,opus");
  expect(pickMimeType(() => false)).toBe("");
});

// Chromium's choice of how a tab capture may change size from its bounds (SelectResolutionPolicyFromCandidates): within (1, 8192), equal bounds fix the resolution, bounds of one aspect (100 * width / height in integers) fix the aspect, anything else lets the frames follow the page within the maximum.
function policy(b: TabVideoBounds): string {
  const within = (n: number) => n > 1 && n < 8192;
  const approx = (w: number, h: number) => Math.floor((100 * w) / h);
  if (![b.minWidth, b.minHeight, b.maxWidth, b.maxHeight].every(within)) return "default";
  if (b.minWidth === b.maxWidth && b.minHeight === b.maxHeight) return "FIXED_RESOLUTION";
  return approx(b.minWidth, b.minHeight) === approx(b.maxWidth, b.maxHeight) ? "FIXED_ASPECT_RATIO" : "ANY_WITHIN_LIMIT";
}

test("a tab is captured at its page's own size and aspect, bounded by the tab's size in device pixels up to 3840 on each side", () => {
  expect(tabVideoBounds({ width: 1600, height: 713 }, 1)).toEqual({ minWidth: 2, minHeight: 2, maxWidth: 1600, maxHeight: 714 });
  expect(tabVideoBounds({ width: 1512, height: 828 }, 2)).toEqual({ minWidth: 2, minHeight: 2, maxWidth: 3024, maxHeight: 1656 });
  // Larger than 3840 device pixels: each side is bounded, and Chrome scales the page down to fit.
  expect(tabVideoBounds({ width: 2560, height: 1300 }, 2)).toMatchObject({ maxWidth: TAB_MAX_EDGE, maxHeight: 2600 });
  expect(tabVideoBounds({ width: 1366, height: 657 }, 1.25)).toMatchObject({ maxWidth: 1708, maxHeight: 822 });
  // A square maximum has the minimum's approximate aspect, so the minimum moves off it.
  expect(tabVideoBounds({ width: 800, height: 800 }, 1)).toEqual({ minWidth: 4, minHeight: 2, maxWidth: 800, maxHeight: 800 });
  // No size from tabs.get: bounded by 3840 on each side only.
  expect(tabVideoBounds(undefined, 2)).toEqual({ minWidth: 4, minHeight: 2, maxWidth: TAB_MAX_EDGE, maxHeight: TAB_MAX_EDGE });
  const sizes = [
    [1600, 800],
    [1280, 720],
    [1366, 657],
    [1920, 961],
    [2560, 1271],
    [1003, 997],
    [1000, 1000],
    [599, 1033],
    [375, 667],
    [3000, 400],
    [400, 3000],
    [7777, 333],
    [1, 1],
  ];
  for (const scale of [1, 1.25, 1.5, 2, 3]) {
    for (const [width, height] of sizes) {
      const b = tabVideoBounds({ width: width!, height: height! }, scale);
      expect(policy(b)).toBe("ANY_WITHIN_LIMIT");
      for (const [max, css] of [[b.maxWidth, width!], [b.maxHeight, height!]] as const) {
        expect(max % 2).toBe(0);
        expect(max).toBeLessThanOrEqual(TAB_MAX_EDGE);
        // At least the tab's side in device pixels, up to 3840, and less than two pixels more.
        expect(max).toBeGreaterThanOrEqual(Math.min(TAB_MAX_EDGE, css * scale));
        expect(max - Math.min(TAB_MAX_EDGE, css * scale)).toBeLessThan(css * scale < 4 ? 4 : 2);
      }
    }
  }
  expect(policy(tabVideoBounds(undefined, 1))).toBe("ANY_WITHIN_LIMIT");
});
