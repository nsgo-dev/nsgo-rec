// The messages between the extension's own contexts, as one discriminated union per receiver. They never cross the extension's boundary, so the type system is their only check (no runtime schema). Every message names its receiver in `to`, since chrome.runtime.sendMessage reaches every extension page at once.
import type { Source } from "./settings";
import type { RecState } from "./state";

// To the service worker, from the popup (start, stop, discard, undo) or the offscreen document (tick, finalized, error). Senders never wait for an answer: the popup may close first, and the worker reports through the state in storage.session.
export type BackgroundMessage =
  // tabId is the tab to record for a tab source, the active tab the popup or shortcut was invoked on.
  | { to: "background"; type: "start"; source: Source; tabId?: number }
  // Stop and keep the recording; during the countdown it cancels.
  | { to: "background"; type: "stop" }
  | { to: "background"; type: "discard" }
  | { to: "background"; type: "undo" }
  // The offscreen document's progress: the countdown's seconds left, or the recording's numbers after each chunk written.
  | { to: "background"; type: "tick"; state: Extract<RecState, { phase: "countdown" | "recording" }> }
  | { to: "background"; type: "finalized"; result: Finalized }
  // Starting failed before anything was recorded: no stream, the picker was cancelled, no space.
  | { to: "background"; type: "error"; id: string; error: string };

// A recording that ended. kept: saved or brought back; discarded: waiting for the Undo window to pass; cancelled: stopped during the countdown, nothing written.
export type Finalized = { id: string; outcome: "kept" | "discarded" | "cancelled"; durationMs: number; chunks: number; bytes: number; error?: string };

// What the worker asks the offscreen document. Only status is answered (with an OffscreenStatus); start reports through ticks. A tab source carries the tab's stream ID and its size, which bounds the recording's size.
export type OffscreenMessage =
  | { to: "offscreen"; type: "start"; id: string; source: Source; streamId?: string; tabSize?: TabSize; countdown: number; tabAudio: boolean; microphone: boolean; videoBitsPerSecond: number }
  | { to: "offscreen"; type: "stop" }
  | { to: "offscreen"; type: "discard" }
  | { to: "offscreen"; type: "status" };

// A tab's size in CSS pixels, from tabs.get: its view's, which the page in it can be drawn smaller than.
export type TabSize = { width: number; height: number };

// The offscreen document's own state, for the worker to resynchronize from after Chrome stopped it.
export type OffscreenStatus = { state: RecState };
