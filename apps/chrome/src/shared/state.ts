// The recording's state as the service worker mirrors it in chrome.storage.session: idle → starting → countdown → recording → finalizing → idle, or discarded for the six seconds an Undo can bring a discarded recording back. The offscreen document, which holds the recording, is the authority; the mirror lets the popup show the state and the worker pick it up again after Chrome stopped it, and storage.session is cleared with the browser, so a crash leaves idle behind.
import type { Source } from "./settings";
import { badgeClock } from "./time";

export const STATE_KEY = "rec";

// How long a discarded recording can be brought back, as desktop Reel's ui.UndoWindow.
export const UNDO_MS = 6000;

// The microphone of a recording that asked for it: on, or not available (no permission, no device), in which case the recording goes on without it.
export type MicStatus = "off" | "on" | "unavailable";

export type RecState =
  // error is why the last recording failed to start or to be written in full; lastId is the recording kept last.
  | { phase: "idle"; error?: RecError; lastId?: string }
  // The worker is creating the offscreen document and asking for the stream; for a window or screen, Chrome's picker is up.
  | { phase: "starting"; id: string; source: Source }
  | { phase: "countdown"; id: string; source: Source; left: number }
  | { phase: "recording"; id: string; source: Source; startedAt: number; elapsedMs: number; chunks: number; bytes: number; mic: MicStatus }
  | { phase: "finalizing"; id: string }
  | { phase: "discarded"; id: string; until: number; durationMs: number };

export type Phase = RecState["phase"];

// A failure the popup shows: too little free space to start, or anything else with the browser's own words.
export type RecError = { kind: "space" } | { kind: "record"; detail: string };

export const IDLE: RecState = { phase: "idle" };

// Phases in which a recording holds a stream: the shortcut stops it and the popup shows Stop or Cancel.
export function isActive(s: RecState): boolean {
  return s.phase === "starting" || s.phase === "countdown" || s.phase === "recording" || s.phase === "finalizing";
}

// The id of the recording the state is about, if any: its files are never offered for recovery or cleaned up.
export function activeId(s: RecState): string | undefined {
  return s.phase === "idle" ? undefined : s.id;
}

// The toolbar badge for a state: the seconds left during the countdown, the recording's time while recording, nothing otherwise. Its background is always the rec color, set once by the worker.
export function badgeText(s: RecState): string {
  if (s.phase === "countdown") return String(s.left);
  if (s.phase === "recording") return badgeClock(s.elapsedMs);
  return "";
}

export function parseState(raw: unknown): RecState {
  const s = raw as RecState | undefined;
  return s && typeof s === "object" && typeof s.phase === "string" ? s : IDLE;
}

export async function readState(): Promise<RecState> {
  return parseState((await chrome.storage.session.get(STATE_KEY))[STATE_KEY]);
}

export async function writeState(s: RecState): Promise<void> {
  await chrome.storage.session.set({ [STATE_KEY]: s });
}
