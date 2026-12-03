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

// Chromium's test for a tab capture that keeps its aspect: both bounds within (1, 8192) and 100 * width / height, in integers, equal for the minimum and the maximum (SelectResolutionPolicyFromCandidates).
function keepsAspect(b: TabVideoBounds): boolean {
  const within = (n: number) => n > 1 && n < 8192;
  const approx = (w: number, h: number) => Math.floor((100 * w) / h);
  return [b.minWidth, b.minHeight, b.maxWidth, b.maxHeight].every(within) && b.minWidth !== b.maxWidth && approx(b.minWidth, b.minHeight) === approx(b.maxWidth, b.maxHeight);
}

test("a tab is captured at its own aspect and size in device pixels, up to 3840 on its longer side", () => {
  expect(tabVideoBounds({ width: 1600, height: 713 }, 1)).toEqual({ minWidth: 326, minHeight: 145, maxWidth: 1600, maxHeight: 713 });
  expect(tabVideoBounds({ width: 1512, height: 861 }, 2)).toEqual({ minWidth: 320, minHeight: 182, maxWidth: 3024, maxHeight: 1722 });
  // Larger than 3840 device pixels: scaled down to it.
  expect(tabVideoBounds({ width: 2560, height: 1300 }, 2)).toMatchObject({ maxWidth: 3840, maxHeight: 1950 });
  // Portrait: the height is the longer side.
  expect(tabVideoBounds({ width: 600, height: 1000 }, 1.5)).toMatchObject({ maxWidth: 900, maxHeight: 1500 });
  // A tab under 320 device pixels gets a minimum equal to its maximum, which Chrome records at that one size.
  expect(tabVideoBounds({ width: 300, height: 200 }, 1)).toEqual({ minWidth: 300, minHeight: 200, maxWidth: 300, maxHeight: 200 });
  const sizes = [
    [1600, 800],
    [1280, 720],
    [1366, 657],
    [1920, 961],
    [2560, 1271],
    [1003, 997],
    [599, 1033],
    [375, 667],
    [3000, 400],
    [400, 3000],
    [7777, 333],
  ];
  for (const scale of [1, 1.25, 1.5, 2, 3]) {
    for (const [width, height] of sizes) {
      const b = tabVideoBounds({ width: width!, height: height! }, scale);
      expect(keepsAspect(b)).toBe(true);
      expect(Math.max(b.maxWidth, b.maxHeight)).toBe(Math.round(Math.min(TAB_MAX_EDGE, Math.max(width!, height!) * scale)));
      // The maximum's aspect is the tab's to within the rounding of a pixel.
      expect(Math.abs(b.maxWidth / b.maxHeight - width! / height!) / (width! / height!)).toBeLessThan(1 / Math.min(b.maxWidth, b.maxHeight));
    }
  }
});
