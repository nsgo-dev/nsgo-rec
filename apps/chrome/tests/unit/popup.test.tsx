// What the popup shows in each state of a recording, rendered to markup with the English messages.
import { expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import en from "../../src/i18n/en.json";
import type { Messages } from "../../src/i18n";
import { translator } from "../../src/shared/i18n";
import type { Entry } from "../../src/shared/recordings";
import { defaults } from "../../src/shared/settings";
import type { RecState } from "../../src/shared/state";
import { Popup, type PopupActions } from "../../src/popup/Popup";

const t = translator("en", en as Messages);
const noop = () => undefined;
const actions: PopupActions = { start: noop, stop: noop, discard: noop, undo: noop, changeSettings: noop, enableMic: noop, openMicSettings: noop, recover: noop, forget: noop, unforget: noop, openShortcuts: noop, openSettings: noop, open: noop };

function render(state: RecState, o: { micPermission?: PermissionState; interrupted?: Entry[]; recent?: Entry[]; forgotten?: { id: string; durationMs: number }; now?: number; microphone?: boolean } = {}): string {
  return renderToStaticMarkup(
    <Popup t={t} state={state} settings={{ ...defaults(), microphone: o.microphone ?? false }} micPermission={o.micPermission ?? "prompt"} interrupted={o.interrupted ?? []} recent={o.recent ?? []} forgotten={o.forgotten ?? null} shortcut="Alt+Shift+E" now={o.now ?? 0} actions={actions} />,
  );
}

// The visible text, one space between elements.
const text = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/\s+/g, " ").trim();

test("idle: the source, sound and countdown choices and Start", () => {
  const html = render({ phase: "idle" });
  expect(text(html)).toBe("Reel Tab Window Screen Tab audio Microphone Countdown Off 3 s 5 s Start Recording Shortcut Alt+Shift+E Change");
  expect(html).toContain('role="radio" aria-checked="true"');
  expect(html).not.toContain('data-testid="error"');
});

test("idle after a failure says why", () => {
  expect(text(render({ phase: "idle", error: { kind: "record", detail: "NotFoundError: Requested device not found" } }))).toContain("Reel couldn't record: NotFoundError: Requested device not found");
  expect(text(render({ phase: "idle", error: { kind: "space" } }))).toContain("There isn't enough free disk space to record.");
});

test("permission denied, a page Chrome does not let extensions record, a full disk, a missing encoder and a tab shared for a window or the screen have words of their own", () => {
  const say = (detail: string) => text(render({ phase: "idle", error: { kind: "record", detail } }));
  expect(say("NotAllowedError: Permission denied by system")).toContain("Your computer doesn't let Chrome record the screen.");
  expect(say("Error: Extension has not been invoked for the current page (see activeTab permission). Chrome pages cannot be captured.")).toContain("Chrome doesn't let extensions record this page.");
  expect(say("QuotaExceededError: The operation failed because it would cause the application to exceed its storage quota.")).toContain("The disk is full. Free up some space, then try again.");
  expect(say("NotSupportedError: Failed to construct 'MediaRecorder': Unsupported mimeType")).toContain("Chrome can't encode this video on this computer.");
  expect(say("WrongSurfaceError: a tab was shared for screen")).toContain("A tab was shared, not a window or the screen.");
  expect(say("NotFoundError: Requested device not found")).toContain("Reel couldn't record: NotFoundError: Requested device not found");
});

test("the gear opens the settings and is named for screen readers", () => {
  expect(render({ phase: "idle" })).toMatch(/<button type="button" aria-label="Settings" title="Settings" data-testid="settings"/);
});

test("the microphone switch is on only with the permission, and a block points to the settings", () => {
  expect(render({ phase: "idle" }, { microphone: true, micPermission: "granted" })).toContain('role="switch" aria-checked="true" data-testid="microphone"');
  expect(render({ phase: "idle" }, { microphone: true, micPermission: "prompt" })).toContain('role="switch" aria-checked="false" data-testid="microphone"');
  expect(text(render({ phase: "idle" }, { micPermission: "denied" }))).toContain("The microphone is blocked for Reel. Open settings");
});

test("a cut-off recording is offered for recovery, with its length", () => {
  const html = render({ phase: "idle" }, { interrupted: [{ id: "1000-abcdef", size: 10, lastModified: 66_000 }] });
  expect(text(html)).toStartWith("Reel A recording was interrupted after 01:05. Discard Recover Tab");
  // Both buttons are described by their own card's text, so several cards stay apart.
  expect(html.match(/aria-describedby="interrupted-1000-abcdef"/g)).toHaveLength(2);
  expect(html).toContain('id="interrupted-1000-abcdef"');
});

test("a discarded cut-off recording can be undone", () => {
  expect(text(render({ phase: "idle" }, { forgotten: { id: "1000-abcdef", durationMs: 65_000 } }))).toStartWith("Reel Discarded 01:05 recording Undo Tab");
});

test("a radio group is one Tab stop, the checked option", () => {
  const html = render({ phase: "idle" });
  const source = html.slice(html.indexOf('data-testid="source"'), html.indexOf('data-testid="tab-audio"'));
  expect(source.match(/tabindex="0"/g)).toHaveLength(1);
  expect(source.match(/tabindex="-1"/g)).toHaveLength(2);
  expect(source).toMatch(/aria-checked="true" tabindex="0"/);
});

test("countdown: the seconds left and Cancel", () => {
  expect(text(render({ phase: "countdown", id: "r", source: "tab", left: 3 }))).toBe("Reel Recording in 3 Cancel Shortcut Alt+Shift+E Change");
  expect(text(render({ phase: "starting", id: "r", source: "screen" }))).toBe("Reel Starting recording Cancel Shortcut Alt+Shift+E Change");
});

test("recording: the time since it started, Discard and Stop", () => {
  const state: RecState = { phase: "recording", id: "r", source: "tab", startedAt: 1_000, elapsedMs: 0, chunks: 0, bytes: 0, mic: "off" };
  expect(text(render(state, { now: 66_500 }))).toBe("Reel 01:05 Discard Stop Shortcut Alt+Shift+E Change");
  expect(text(render({ ...state, mic: "unavailable" }, { now: 1_000 }))).toBe("Reel 00:00 Recording without the microphone. Discard Stop Shortcut Alt+Shift+E Change");
});

test("finalizing and discarded with Undo", () => {
  expect(text(render({ phase: "finalizing", id: "r" }))).toBe("Reel Stopping recording Shortcut Alt+Shift+E Change");
  expect(text(render({ phase: "discarded", id: "r", until: 1, durationMs: 5_400 }))).toBe("Reel Discarded 00:05 recording Undo Shortcut Alt+Shift+E Change");
});

test("the recordings kept last are listed under Recent, by title or default title, with length and age", () => {
  const now = new Date(2026, 11, 2, 12, 0, 0).getTime();
  const kept = (id: string, createdAt: number, durationMs: number, name?: string): Entry => ({ id, size: 1, lastModified: createdAt, meta: { id, createdAt, source: "tab", mimeType: "video/webm", state: "done", durationMs, name } });
  const html = render({ phase: "idle" }, { now, recent: [kept("b", now - 30_000, 42_000, "Demo"), kept("a", new Date(2026, 11, 2, 9, 5, 7).getTime(), 65_000)] });
  expect(text(html)).toContain("Start Recording Recent Demo 00:42 · Just now Recording 2026-12-02 at 09.05.07 01:05 · 2 hr ago Shortcut");
  expect(html.match(/data-testid="recent-item"/g)).toHaveLength(2);
  expect(render({ phase: "idle" })).not.toContain('data-testid="recent"');
});
