// Spike service worker (#41): it holds no media, only creates the offscreen document, asks for stream IDs and forwards them, as the real one will. Every probe's outcome is kept in chrome.storage.local under "probe:<name>" for the Playwright tests to read.

import type { OffscreenRequest, ProbeResult } from "./messages";

const OFFSCREEN_URL = "offscreen.html";

async function record(name: string, result: ProbeResult): Promise<void> {
  await chrome.storage.local.set({ [`probe:${name}`]: { ...result, at: Date.now() } });
}

function describe(e: unknown): string {
  return e instanceof Error ? `${e.name}: ${e.message}` : String(e);
}

// Overlapping calls (a click and the shortcut, a double press) share one creation: two that both saw no document would both create one, and the second throws "Only a single offscreen document may be created".
let creating: Promise<void> | null = null;

function ensureOffscreen(): Promise<void> {
  creating ??= (async () => {
    const open = await chrome.runtime.getContexts({ contextTypes: [chrome.runtime.ContextType.OFFSCREEN_DOCUMENT] });
    if (open.length > 0) return;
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

function toOffscreen(msg: OffscreenRequest): Promise<ProbeResult> {
  return chrome.runtime.sendMessage({ ...msg, target: "offscreen" });
}

// The offscreen document must exist before the stream ID is asked for: the ID is single use and expires within seconds.
async function captureTab(tabId: number, trigger: string, writer: "writable" | "sync"): Promise<ProbeResult> {
  try {
    await ensureOffscreen();
    const streamId = await chrome.tabCapture.getMediaStreamId({ targetTabId: tabId });
    return await toOffscreen({ type: "start-tab", streamId, writer, name: `tab-${trigger}` });
  } catch (e) {
    return { ok: false, error: describe(e) };
  }
}

async function toggle(tab: chrome.tabs.Tab | undefined, trigger: string): Promise<void> {
  const { writer = "writable" } = (await chrome.storage.local.get("writer")) as { writer?: "writable" | "sync" };
  if (tab?.id === undefined) return record(`tab-${trigger}`, { ok: false, error: "no tab" });
  await record(`tab-${trigger}`, await captureTab(tab.id, trigger, writer));
}

chrome.action.onClicked.addListener((tab) => void toggle(tab, "action"));
chrome.commands.onCommand.addListener((command, tab) => {
  if (command === "toggle-recording") void toggle(tab, "command");
});

// desktopCapture's chooser, from the service worker, with or without a target tab; its ID is then consumed in the offscreen document.
function chooseDesktop(tab: chrome.tabs.Tab | undefined, waitMs: number): Promise<{ streamId: string; canRequestAudioTrack: boolean } | "pending"> {
  return new Promise((resolve, reject) => {
    let request = 0;
    // Still unanswered: the chooser is up and waiting for the user, or never showed; close it and say so.
    const timer = setTimeout(() => {
      chrome.desktopCapture.cancelChooseDesktopMedia(request);
      resolve("pending");
    }, waitMs);
    const T = chrome.desktopCapture.DesktopCaptureSourceType;
    const sources = [T.SCREEN, T.WINDOW, T.TAB, T.AUDIO];
    const done = (streamId: string, options: { canRequestAudioTrack: boolean }) => {
      clearTimeout(timer);
      if (streamId) resolve({ streamId, canRequestAudioTrack: options.canRequestAudioTrack });
      else reject(new Error("chooser cancelled or failed"));
    };
    try {
      request = tab ? chrome.desktopCapture.chooseDesktopMedia(sources, tab, done) : chrome.desktopCapture.chooseDesktopMedia(sources, done);
    } catch (e) {
      reject(e);
    }
  });
}

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (msg?.target === "background-tick") {
    chrome.storage.session.set({ tick: msg.tick }).then(() => sendResponse({ ok: true }));
    return true;
  }
  if (msg?.target !== "background") return false;
  const run = async (): Promise<ProbeResult> => {
    switch (msg.type) {
      case "offscreen":
        await ensureOffscreen();
        return { ok: true };
      case "offscreen-request":
        await ensureOffscreen();
        return toOffscreen(msg.request);
      // From the popup's Start: opening the popup invoked the extension on the active tab, as a click on the action does.
      case "capture-tab": {
        const { writer = "writable" } = (await chrome.storage.local.get("writer")) as { writer?: "writable" | "sync" };
        const result = await captureTab(msg.tabId, msg.trigger ?? "message", writer);
        await record(`tab-${msg.trigger ?? "message"}`, result);
        return result;
      }
      case "close-offscreen":
        await chrome.offscreen.closeDocument().catch(() => undefined);
        return { ok: true };
      case "desktop": {
        if (!chrome.desktopCapture) return { ok: false, error: "desktopCapture permission not granted" };
        await ensureOffscreen();
        const chosen = await chooseDesktop(msg.withTab ? sender.tab : undefined, msg.waitMs ?? 8000);
        if (chosen === "pending") return { ok: false, pending: true, error: "chooser unanswered" };
        return toOffscreen({ type: "start-desktop", streamId: chosen.streamId, audio: chosen.canRequestAudioTrack, name: "desktop" });
      }
      default:
        return { ok: false, error: `unknown ${msg.type}` };
    }
  };
  run().then(sendResponse, (e) => sendResponse({ ok: false, error: describe(e) }));
  return true;
});
