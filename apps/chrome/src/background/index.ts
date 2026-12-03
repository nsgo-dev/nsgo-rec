// The service worker: it coordinates recording and holds no media (ARCHITECTURE.md, Chrome extension). It creates the offscreen document, gets the tab's stream ID, forwards Start, Stop and Discard, opens the editor for a recording kept, and mirrors the offscreen document's state into chrome.storage.session and the toolbar badge. Chrome stops an idle worker after 30 seconds, also mid-recording; the offscreen document's next tick starts it again, and resync() picks the state up from the mirror and the offscreen document.
import { REC } from "../shared/colors";
import type { BackgroundMessage, Finalized, OffscreenMessage, OffscreenStatus, TabSize } from "../shared/messages";
import { cleanup, newId, openEditor, remove, updateMeta } from "../shared/recordings";
import { loadSettings, VIDEO_BITS, type Source } from "../shared/settings";
import { activeId, badgeText, isActive, readState, UNDO_MS, writeState, type RecState } from "../shared/state";
import { TOGGLE_RECORDING } from "../shared/shortcut";
import { hasSpace } from "./space";

const OFFSCREEN_URL = "src/offscreen/index.html";

// The badge shows the countdown and the recording's time on the rec color. Chrome resets the action's colors on browser startup and when the extension is turned off and on, which fires neither onStartup nor onInstalled, so they are set again whenever the worker starts.
function setUpBadge(): void {
  void chrome.action.setBadgeBackgroundColor({ color: REC });
  void chrome.action.setBadgeTextColor({ color: "#FFFFFF" });
}

// Every event is handled after the one before it has finished, so two never act on the same state: a click and the shortcut at once start one recording, and a tick never overwrites the state Stop just set.
let queue: Promise<void> = Promise.resolve();

function serial(task: () => Promise<void>): void {
  queue = queue.then(task).catch((e) => console.error("reel:", e));
}

function describe(e: unknown): string {
  return e instanceof Error ? `${e.name}: ${e.message}` : String(e);
}

// Every change of state goes through here: the mirror for the popup and the next worker, and the badge.
async function commit(s: RecState): Promise<void> {
  await writeState(s);
  await chrome.action.setBadgeText({ text: badgeText(s) });
}

async function hasOffscreen(): Promise<boolean> {
  const open = await chrome.runtime.getContexts({ contextTypes: [chrome.runtime.ContextType.OFFSCREEN_DOCUMENT] });
  return open.length > 0;
}

// Overlapping starts (a click and the shortcut, a double press) share one creation: two that both saw no document would both create one, and the second throws "Only a single offscreen document may be created".
let creating: Promise<void> | null = null;

function ensureOffscreen(): Promise<void> {
  creating ??= (async () => {
    if (await hasOffscreen()) return;
    await chrome.offscreen.createDocument({
      url: OFFSCREEN_URL,
      reasons: [chrome.offscreen.Reason.USER_MEDIA, chrome.offscreen.Reason.DISPLAY_MEDIA],
      justification: "Record the tab, window or screen the user chose",
    });
  })().finally(() => {
    creating = null;
  });
  return creating;
}

// Closing the document ends Chrome's recording indicator with it.
async function closeOffscreen(): Promise<void> {
  if (await hasOffscreen()) await chrome.offscreen.closeDocument().catch(() => undefined);
}

function toOffscreen(msg: OffscreenMessage): void {
  chrome.runtime.sendMessage(msg).catch(() => undefined);
}

// The tab's size in CSS pixels, which tabs.get gives without the tabs permission, or undefined for a tab that has none (minimized). It is the size of the tab's view (WebContents::GetContainerBounds, ExtensionTabUtil::CreateTabObject), not of the page drawn in it, so the capture takes it as a ceiling on the recording's size, never as its shape (tabVideoBounds).
async function sizeOf(tabId: number): Promise<TabSize | undefined> {
  const { width, height } = await chrome.tabs.get(tabId);
  return width && height ? { width, height } : undefined;
}

async function start(source: Source, tabId: number | undefined): Promise<void> {
  const current = await readState();
  if (isActive(current)) return;
  if (current.phase === "discarded") await forget(current.id);
  const settings = await loadSettings();
  const id = newId();
  await commit({ phase: "starting", id, source });
  try {
    if (!(await hasSpace())) {
      await commit({ phase: "idle", error: { kind: "space" } });
      return;
    }
    if (source === "tab" && tabId === undefined) throw new Error("no tab to record");
    // The document must exist before the stream ID is asked for: the ID is single use and expires within seconds.
    await ensureOffscreen();
    const streamId = source === "tab" ? await chrome.tabCapture.getMediaStreamId({ targetTabId: tabId }) : undefined;
    const tabSize = source === "tab" ? await sizeOf(tabId!) : undefined;
    toOffscreen({ to: "offscreen", type: "start", id, source, streamId, tabSize, countdown: settings.countdown, tabAudio: settings.tabAudio, microphone: settings.microphone, videoBitsPerSecond: VIDEO_BITS[settings.bitrate] });
  } catch (e) {
    await commit({ phase: "idle", error: { kind: "record", detail: describe(e) } });
    await closeOffscreen();
  }
}

// The offscreen document's own state, or undefined when it is gone or does not answer (its renderer crashed).
async function offscreenState(): Promise<RecState | undefined> {
  if (!(await hasOffscreen())) return undefined;
  const status = (await chrome.runtime.sendMessage({ to: "offscreen", type: "status" } satisfies OffscreenMessage).catch(() => undefined)) as OffscreenStatus | undefined;
  return status?.state;
}

// Stop and Cancel ask the offscreen document first instead of trusting the mirror: a document that died or never got its Start would never answer with finalized, and the state would stay "finalizing" or "starting" until the worker restarted. Such a document is closed and the state goes idle; a recording it cut off stays in OPFS for the popup to recover.
async function stop(discard: boolean): Promise<void> {
  const s = await readState();
  if (!isActive(s)) return;
  const doc = await offscreenState();
  if (!doc || !isActive(doc)) {
    await commit({ phase: "idle" });
    return closeOffscreen();
  }
  if (s.phase === "recording") await commit({ phase: "finalizing", id: s.id });
  toOffscreen({ to: "offscreen", type: discard ? "discard" : "stop" });
}

// Deletes a discarded recording for good once its Undo window has passed, or at once when another recording starts; not one Undo brought back.
async function forget(id: string): Promise<void> {
  const s = await readState();
  if (s.phase !== "discarded" || s.id !== id) return;
  await commit({ phase: "idle" });
  await remove(id);
}

function scheduleForget(s: Extract<RecState, { phase: "discarded" }>): void {
  setTimeout(() => serial(() => forget(s.id)), Math.max(0, s.until - Date.now()));
}

async function undo(): Promise<void> {
  const s = await readState();
  if (s.phase !== "discarded" || Date.now() > s.until) return;
  await updateMeta(s.id, { state: "done", discardedAt: undefined });
  await commit({ phase: "idle", lastId: s.id });
  await openEditor(s.id);
}

async function finalized(r: Finalized): Promise<void> {
  if (r.outcome === "discarded") {
    const s: RecState = { phase: "discarded", id: r.id, until: Date.now() + UNDO_MS, durationMs: r.durationMs };
    await commit(s);
    scheduleForget(s);
  } else if (r.outcome === "kept") await commit({ phase: "idle", lastId: r.id, ...(r.error ? { error: { kind: "record", detail: r.error } } : {}) });
  else await commit({ phase: "idle" });
  await closeOffscreen();
  // A kept recording opens in the editor, as desktop Reel opens its processing panel.
  if (r.outcome === "kept") await openEditor(r.id);
}

async function tick(next: Extract<RecState, { phase: "countdown" | "recording" }>): Promise<void> {
  const s = await readState();
  // A chunk written while the recording stops must not bring "recording" back.
  if (s.phase === "finalizing" && s.id === next.id) return;
  await commit(next);
}

async function toggle(tab: chrome.tabs.Tab | undefined): Promise<void> {
  const s = await readState();
  if (isActive(s)) return stop(false);
  const { source } = await loadSettings();
  return start(source, tab?.id);
}

// After Chrome restarted the worker (or the browser), takes the state up again: the offscreen document's, if one runs, else idle, since a recording cannot outlive its document. A recording cut off that way stays in OPFS for the popup to recover. The day-old and discarded recordings are cleaned up here too.
async function resync(): Promise<void> {
  let s = await readState();
  if (isActive(s)) {
    if (await hasOffscreen()) {
      const doc = await offscreenState();
      if (doc) s = doc;
      // An offscreen document that records nothing (the worker stopped before it sent Start) only holds Chrome's indicator.
      if (s.phase === "idle") await closeOffscreen();
    } else s = { phase: "idle" };
    await commit(s);
  } else await chrome.action.setBadgeText({ text: badgeText(s) });
  if (s.phase === "discarded") scheduleForget(s);
  await cleanup(Date.now(), activeId(s));
}

setUpBadge();

chrome.commands.onCommand.addListener((command, tab) => {
  if (command === TOGGLE_RECORDING) serial(() => toggle(tab));
});

chrome.runtime.onMessage.addListener((msg: BackgroundMessage) => {
  if (msg?.to !== "background") return false;
  serial(() => handle(msg));
  return false;
});

function handle(msg: BackgroundMessage): Promise<void> {
  switch (msg.type) {
    case "start":
      return start(msg.source, msg.tabId);
    case "stop":
      return stop(false);
    case "discard":
      return stop(true);
    case "undo":
      return undo();
    case "tick":
      return tick(msg.state);
    case "finalized":
      return finalized(msg.result);
    case "error":
      return commit({ phase: "idle", error: { kind: "record", detail: msg.error } }).then(closeOffscreen);
  }
}

serial(resync);
