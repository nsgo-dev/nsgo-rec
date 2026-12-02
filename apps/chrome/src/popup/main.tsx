import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import "../ui/app.css";
import { loadTranslator } from "../shared/i18n";
import type { BackgroundMessage } from "../shared/messages";
import { micPermission, micSettingsUrl, PERMISSION_PAGE } from "../shared/mic";
import { cleanup, interruptedMs, list, openEditor, readMeta, recent, recoverable, remove, updateMeta, type Entry } from "../shared/recordings";
import { loadSettings, saveSettings, SETTINGS_KEY, normalize, type Settings } from "../shared/settings";
import { activeId, parseState, readState, STATE_KEY, UNDO_MS, type RecState } from "../shared/state";
import { recordingShortcut, SHORTCUTS_URL } from "../shared/shortcut";
import { Popup, type PopupActions } from "./Popup";

// Fire and forget: the worker reports through storage.session, and the popup may close before an answer would come (ARCHITECTURE.md, Chrome extension, 1).
function send(msg: BackgroundMessage): Promise<unknown> {
  return chrome.runtime.sendMessage(msg).catch(() => undefined);
}

// The recordings cut off by a crash, and the kept ones listed under Recent.
async function recordingsNow(state: RecState): Promise<{ interrupted: Entry[]; recent: Entry[] }> {
  const entries = await list();
  return { interrupted: recoverable(entries, activeId(state)), recent: recent(entries, activeId(state)) };
}

const state0 = await readState();
await cleanup(Date.now(), activeId(state0));
const settings0 = await loadSettings();
const [{ lang, t }, commands, mic0, recordings0] = await Promise.all([loadTranslator(settings0.language), chrome.commands.getAll(), micPermission(), recordingsNow(state0)]);
document.documentElement.lang = lang;
document.title = t("appName");

function App() {
  const [state, setState] = useState(state0);
  const [settings, setSettings] = useState<Settings>(settings0);
  const [mic, setMic] = useState(mic0);
  const [recordings, setRecordings] = useState(recordings0);
  const [now, setNow] = useState(Date.now());
  const [forgotten, setForgotten] = useState<{ id: string; durationMs: number } | null>(null);

  useEffect(() => {
    const onChanged = (changes: Record<string, chrome.storage.StorageChange>, area: string) => {
      if (area === "session" && STATE_KEY in changes) setState(parseState(changes[STATE_KEY]!.newValue));
      if (area === "local" && SETTINGS_KEY in changes) setSettings(normalize(changes[SETTINGS_KEY]!.newValue));
    };
    chrome.storage.onChanged.addListener(onChanged);
    return () => chrome.storage.onChanged.removeListener(onChanged);
  }, []);

  useEffect(() => {
    if (state.phase !== "recording") return;
    const timer = setInterval(() => setNow(Date.now()), 250);
    return () => clearInterval(timer);
  }, [state.phase]);

  const refreshRecordings = async () => setRecordings(await recordingsNow(state));

  const actions: PopupActions = {
    start: async () => {
      const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
      // Opening the popup invoked the extension on the active tab, which lets the worker capture it. The popup closes so the countdown on the badge and Chrome's picker are in view; it waits briefly for the message to be on its way.
      await Promise.race([send({ to: "background", type: "start", source: settings.source, tabId: tab?.id }), new Promise((r) => setTimeout(r, 300))]);
      window.close();
    },
    stop: () => void send({ to: "background", type: "stop" }),
    discard: () => void send({ to: "background", type: "discard" }),
    undo: () => void send({ to: "background", type: "undo" }),
    changeSettings: (change) => void saveSettings(change),
    enableMic: async () => {
      const permission = await micPermission();
      setMic(permission);
      if (permission === "granted") await saveSettings({ microphone: true });
      // Only a visible extension page can show the permission prompt; it turns the microphone on once allowed.
      else if (permission === "prompt") await chrome.tabs.create({ url: chrome.runtime.getURL(PERMISSION_PAGE) });
    },
    openMicSettings: () => void chrome.tabs.create({ url: micSettingsUrl() }),
    recover: async (id) => {
      await updateMeta(id, { state: "done", recovered: true });
      await refreshRecordings();
      await openEditor(id);
    },
    // Marked discarded rather than deleted at once, so a misclick can be undone as a live recording's Discard can. If the popup closes first, the next cleanup (popup or worker) deletes it once the Undo window has passed.
    forget: async (e) => {
      const durationMs = interruptedMs(e);
      await updateMeta(e.id, { state: "discarded", discardedAt: Date.now(), durationMs });
      await refreshRecordings();
      setForgotten({ id: e.id, durationMs });
      // Undo sets the Meta back to "recording", which keeps the file.
      setTimeout(async () => {
        setForgotten((f) => (f?.id === e.id ? null : f));
        if ((await readMeta(e.id))?.state === "discarded") await remove(e.id);
      }, UNDO_MS);
    },
    unforget: async (id) => {
      setForgotten(null);
      await updateMeta(id, { state: "recording", discardedAt: undefined });
      await refreshRecordings();
    },
    openShortcuts: () => void chrome.tabs.create({ url: SHORTCUTS_URL }),
    openSettings: () => void chrome.runtime.openOptionsPage().then(() => window.close()),
    open: (id) => void openEditor(id).then(() => window.close()),
  };

  return <Popup t={t} state={state} settings={settings} micPermission={mic} interrupted={recordings.interrupted} recent={recordings.recent} forgotten={forgotten} shortcut={recordingShortcut(commands)} now={now} actions={actions} />;
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
