// The editor's pure parts and what it shows: the trim range, the codecs each format is written with, sizes, the recent list's picks and ages, and the page in its states, rendered to markup with the English messages.
import { expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import en from "../../src/i18n/en.json";
import type { Messages } from "../../src/i18n";
import { Editor, previewBox, type EditorActions, type EditorProps } from "../../src/editor/Editor";
import { bytesText, estimateVideo } from "../../src/editor/estimate";
import { exportName, pickCodecs, type Probe } from "../../src/editor/export";
import { clampTo, frameStep, moveHandle, percent, snap, timeAt } from "../../src/editor/trim";
import { translator } from "../../src/shared/i18n";
import { recent, RECENT, title, type Entry } from "../../src/shared/recordings";
import { relativeTime } from "../../src/shared/time";

const t = translator("en", en as Messages);

test("a handle snaps to a frame, stays within the recording and a frame from the other end", () => {
  const r = { start: 0, end: 10 };
  // Whole seconds stay whole, so the range reads 00:02 rather than 00:01.
  expect(moveHandle(r, "start", 2.01, 10, 30).start).toBe(2);
  expect(moveHandle(r, "start", 1 / 30 + 29 / 30, 10, 30).start).toBe(1);
  expect(moveHandle(r, "start", -3, 10, 30).start).toBe(0);
  expect(moveHandle(r, "start", 12, 10, 30).start).toBeCloseTo(10 - 1 / 30, 9);
  expect(moveHandle(r, "end", 20, 10, 30).end).toBe(10);
  expect(moveHandle({ start: 4, end: 10 }, "end", 1, 10, 30).end).toBeCloseTo(4 + 1 / 30, 9);
  // Moving one end leaves the other as it was.
  expect(moveHandle({ start: 1, end: 9 }, "end", 5, 10, 30).start).toBe(1);
  expect(snap(0.52, 10)).toBeCloseTo(0.5, 9);
  expect(frameStep(25)).toBeCloseTo(0.04, 9);
  // An unknown frame rate steps as 30 fps.
  expect(frameStep(0)).toBeCloseTo(1 / 30, 9);
});

test("the track maps pixels to time and time to percent, and clicks seek within the range", () => {
  expect(timeAt(150, 600, 12)).toBe(3);
  expect(timeAt(-10, 600, 12)).toBe(0);
  expect(timeAt(900, 600, 12)).toBe(12);
  expect(timeAt(10, 0, 12)).toBe(0);
  expect(percent(3, 12)).toBe(25);
  expect(percent(3, 0)).toBe(0);
  expect(clampTo({ start: 2, end: 8 }, 1)).toBe(2);
  expect(clampTo({ start: 2, end: 8 }, 9)).toBe(8);
  expect(clampTo({ start: 2, end: 8 }, 5)).toBe(5);
});

const vp9: Pick<Probe, "videoCodec" | "audio"> = { videoCodec: "vp9", audio: { codec: "opus", sampleRate: 48000, channels: 2 } };
const all = () => true;

test("MP4 is H.264 with AAC where the browser encodes them, else Opus (Linux) or VP9", () => {
  expect(pickCodecs("mp4", vp9, all, all)).toEqual({ video: "avc", audio: "aac" });
  expect(pickCodecs("mp4", vp9, all, (c) => c !== "aac")).toEqual({ video: "avc", audio: "opus" });
  // Without H.264 the recording's VP9 is copied into the MP4.
  expect(pickCodecs("mp4", vp9, (c) => c !== "avc", all)).toEqual({ video: "vp9", audio: "aac" });
  // A recording MediaRecorder wrote in H.264 is copied.
  expect(pickCodecs("mp4", { ...vp9, videoCodec: "avc" }, () => false, (c) => c === "aac")).toEqual({ video: "avc", audio: "aac" });
  expect(pickCodecs("mp4", { ...vp9, videoCodec: "avc" }, () => false, () => false)).toEqual({ video: "avc", audio: "opus" });
});

test("WebM keeps the recording's VP9 or VP8 and Opus, so nothing is encoded again", () => {
  expect(pickCodecs("webm", vp9, () => false, () => false)).toEqual({ video: "vp9", audio: "opus" });
  expect(pickCodecs("webm", { ...vp9, videoCodec: "vp8" }, all, all)).toEqual({ video: "vp8", audio: "opus" });
  // An H.264 recording (MediaRecorder's last choice) is encoded to VP9, or VP8 without it.
  expect(pickCodecs("webm", { ...vp9, videoCodec: "avc" }, all, all)).toEqual({ video: "vp9", audio: "opus" });
  expect(pickCodecs("webm", { ...vp9, videoCodec: "avc" }, (c) => c === "vp8", all)).toEqual({ video: "vp8", audio: "opus" });
});

test("a recording without sound exports without audio, and no encoder at all means no export", () => {
  expect(pickCodecs("mp4", { videoCodec: "vp9", audio: null }, all, () => false)).toEqual({ video: "avc", audio: null });
  expect(pickCodecs("webm", { videoCodec: "avc", audio: null }, () => false, all)).toBeNull();
  expect(pickCodecs("mp4", { videoCodec: "vp9", audio: { codec: "vorbis", sampleRate: 48000, channels: 2 } }, all, () => false)).toBeNull();
});

test("an export is written beside its recording, so it goes with it, to a file of its own", () => {
  expect(exportName("1764670767000-a1b2c3", "mp4", "1764670800000-0a0b0c")).toBe("1764670767000-a1b2c3.export.1764670800000-0a0b0c.mp4");
  expect(exportName("1764670767000-a1b2c3", "gif").split(".")[0]).toBe("1764670767000-a1b2c3");
  expect(exportName("1764670767000-a1b2c3", "gif")).toEndWith(".gif");
  expect(exportName("1764670767000-a1b2c3", "webm")).not.toBe(exportName("1764670767000-a1b2c3", "webm"));
});

test("sizes read as desktop Reel writes them, and a video's estimate follows the part kept", () => {
  expect(bytesText(t, 999)).toBe("999 bytes");
  expect(bytesText(t, 1)).toBe("1 byte");
  expect(bytesText(t, 640_400)).toBe("640 KB");
  expect(bytesText(t, 4_800_000)).toBe("4.8 MB");
  expect(bytesText(t, 1_234_000_000)).toBe("1.2 GB");
  expect(estimateVideo(10_000_000, 2.5, 10)).toBe(2_500_000);
  expect(estimateVideo(10_000_000, 12, 10)).toBe(10_000_000);
  expect(estimateVideo(10_000_000, 1, 0)).toBe(10_000_000);
});

function entry(id: string, state: "recording" | "done" | "discarded", size = 1, name?: string): Entry {
  return { id, size, lastModified: 0, meta: { id, createdAt: Number(id.split("-")[0]), source: "tab", mimeType: "video/webm", state, name } };
}

test("Recent lists the three newest kept recordings, never a cut-off, discarded, empty or running one", () => {
  const entries = [entry("6-a", "done"), entry("5-a", "recording"), entry("4-a", "discarded"), entry("3-a", "done", 0), entry("2-a", "done"), entry("1-a", "done"), entry("0-a", "done")];
  expect(RECENT).toBe(3);
  expect(recent(entries).map((e) => e.id)).toEqual(["6-a", "2-a", "1-a"]);
  expect(recent(entries, "6-a").map((e) => e.id)).toEqual(["2-a", "1-a", "0-a"]);
});

test("a recording's title is the one given, else its default name", () => {
  const at = new Date(2026, 11, 2, 10, 39, 27).getTime();
  expect(title(entry(`${at}-a`, "done", 1, "Demo"))).toBe("Demo");
  expect(title(entry(`${at}-a`, "done"))).toBe("Recording 2026-12-02 at 10.39.27");
  expect(title({ id: `${at}-a` })).toBe("Recording 2026-12-02 at 10.39.27");
});

test("ages read as desktop Reel's recent list", () => {
  const now = new Date(2026, 11, 2, 12, 0, 0).getTime();
  expect(relativeTime(t, now, now - 59_000)).toBe("Just now");
  expect(relativeTime(t, now, now - 5 * 60_000)).toBe("5 min ago");
  expect(relativeTime(t, now, now - 2 * 3_600_000)).toBe("2 hr ago");
  expect(relativeTime(t, now, new Date(2026, 11, 1, 23, 0).getTime())).toBe("Yesterday");
  expect(relativeTime(t, now, new Date(2026, 10, 30, 23, 0).getTime())).toBe("2 days ago");
});

const noop = () => undefined;
const actions: EditorActions = { rename: noop, commitName: noop, setRange: noop, seek: noop, togglePlay: noop, setFormat: noop, setGifFPS: noop, setGifScale: noop, save: noop, cancel: noop, showInFolder: noop };
const probe: Probe = { duration: 10, width: 1280, height: 720, fps: 30, videoCodec: "vp9", audio: { codec: "opus", sampleRate: 48000, channels: 2 } };

function render(o: Partial<EditorProps> = {}): string {
  const props: EditorProps = { t, name: "", defaultName: "Recording 2026-12-02 at 10.39.27", probe, src: "blob:x", range: { start: 1, end: 9 }, position: 1, playing: false, format: "webm", gifFPS: 15, gifScale: 50, codecs: { video: "vp9", audio: "opus" }, size: "≈ 4.8 MB", gifLarge: null, progress: null, saved: null, error: null, actions, ...o };
  return renderToStaticMarkup(<Editor {...props} />);
}

const text = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/\s+/g, " ").trim();

test("the editor shows the title, details, trim range, format, codecs, size and Save", () => {
  const html = render();
  expect(html).toContain('placeholder="Recording 2026-12-02 at 10.39.27"');
  expect(html).toContain('aria-label="Recording title"');
  expect(text(html)).toBe("1280×720 · 30fps Drag the handles to trim · click the track to seek 00:01 – 00:09 · Keep 00:08 ≈ 4.8 MB WebM MP4 GIF VP9 · Opus Save As… Save");
  expect(html).toContain('role="slider" tabindex="0" aria-label="Trim start" aria-valuemin="0" aria-valuemax="10" aria-valuenow="1" aria-valuetext="00:01"');
  expect(html).toContain('aria-label="Trim end"');
  // The kept part is outlined from 10 % to 90 % of the track.
  expect(html).toContain("left:10%;width:80%");
});

test("MP4 says which codecs it uses, and Opus sound is pointed out", () => {
  expect(text(render({ format: "mp4", codecs: { video: "avc", audio: "aac" } }))).toContain("H.264 · AAC Save As…");
  const opus = text(render({ format: "mp4", codecs: { video: "avc", audio: "opus" } }));
  expect(opus).toContain("H.264 · Opus This browser can't encode AAC, so the MP4's sound is Opus.");
  const none = render({ format: "mp4", codecs: null });
  expect(text(none)).toContain("This browser can't encode MP4.");
  expect(none).toContain('disabled="" class');
});

test("GIF shows its frame rate and size, and warns when it would be large", () => {
  const html = render({ format: "gif", codecs: undefined, size: "≈ 1.2 MB" });
  expect(text(html)).toContain("≈ 1.2 MB 10 fps 15 fps 24 fps 100% 75% 50% 25% WebM MP4 GIF Save As… Save");
  expect(html).not.toContain("VP9");
  expect(text(render({ format: "gif", codecs: undefined, gifLarge: "≈ 64.0 MB" }))).toContain("This GIF could be about ≈ 64.0 MB.");
});

test("an export under way shows its progress and Cancel instead of Save; a finished save shows its folder", () => {
  const busy = render({ progress: 0.42 });
  expect(busy).toContain('role="progressbar" aria-label="Exporting" aria-valuemin="0" aria-valuemax="100" aria-valuenow="42"');
  expect(text(busy)).toContain("42% Cancel");
  expect(text(busy)).not.toContain("Save");
  expect(text(render({ saved: "Reel" }))).toContain("Saved to Reel Show in folder Save As… Save");
  expect(text(render({ error: "Reel couldn't export the recording: Error: x" }))).toContain("Reel couldn't export the recording: Error: x");
});

test("the preview box takes the recording's shape within the column and 62 % of the window's height", () => {
  expect(previewBox(3024, 1656)).toEqual({ aspectRatio: "3024 / 1656", width: "min(100%, calc(62vh * 3024 / 1656))" });
});
