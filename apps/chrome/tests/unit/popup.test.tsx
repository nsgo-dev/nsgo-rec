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
const actions: PopupActions = { start: noop, stop: noop, discard: noop, undo: noop, changeSettings: noop, enableMic: noop, openMicSettings: noop, recover: noop, forget: noop, openShortcuts: noop };

function render(state: RecState, o: { micPermission?: PermissionState; interrupted?: Entry[]; now?: number; microphone?: boolean } = {}): string {
  return renderToStaticMarkup(
    <Popup t={t} state={state} settings={{ ...defaults(), microphone: o.microphone ?? false }} micPermission={o.micPermission ?? "prompt"} interrupted={o.interrupted ?? []} shortcut="Alt+Shift+E" now={o.now ?? 0} actions={actions} />,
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

test("the microphone switch is on only with the permission, and a block points to the settings", () => {
  expect(render({ phase: "idle" }, { microphone: true, micPermission: "granted" })).toContain('role="switch" aria-checked="true" data-testid="microphone"');
  expect(render({ phase: "idle" }, { microphone: true, micPermission: "prompt" })).toContain('role="switch" aria-checked="false" data-testid="microphone"');
  expect(text(render({ phase: "idle" }, { micPermission: "denied" }))).toContain("The microphone is blocked for Reel. Open settings");
});

test("a cut-off recording is offered for recovery, with its length", () => {
  const html = render({ phase: "idle" }, { interrupted: [{ id: "1000-abcdef", size: 10, lastModified: 66_000 }] });
  expect(text(html)).toStartWith("Reel A recording was interrupted after 01:05. Discard Recover Tab");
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
