import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import "../ui/app.css";
import { loadTranslator, type Translate } from "../shared/i18n";
import { privacyUrl } from "../shared/languages";
import { micPermission, micSettingsUrl, PERMISSION_PAGE } from "../shared/mic";
import { loadSettings, normalize, saveSettings, SETTINGS_KEY, type Settings } from "../shared/settings";
import { recordingShortcut, SHORTCUTS_URL } from "../shared/shortcut";
import { Options, type OptionsActions } from "./Options";

const settings0 = await loadSettings();
const [translator0, commands, mic0] = await Promise.all([loadTranslator(settings0.language), chrome.commands.getAll(), micPermission()]);

function show(lang: string, t: Translate): void {
  document.documentElement.lang = lang;
  document.title = t("settingsTitle");
}
show(translator0.lang, translator0.t);

function App() {
  const [settings, setSettings] = useState<Settings>(settings0);
  const [translator, setTranslator] = useState(translator0);
  const [mic, setMic] = useState(mic0);
  const [shortcut, setShortcut] = useState(recordingShortcut(commands));

  // Changes made elsewhere (the popup, the permission page) show here too, and a new language applies at once.
  useEffect(() => {
    const onChanged = (changes: Record<string, chrome.storage.StorageChange>, area: string) => {
      if (area === "local" && SETTINGS_KEY in changes) setSettings(normalize(changes[SETTINGS_KEY]!.newValue));
    };
    chrome.storage.onChanged.addListener(onChanged);
    return () => chrome.storage.onChanged.removeListener(onChanged);
  }, []);
  useEffect(() => {
    let current = true;
    void loadTranslator(settings.language).then((next) => {
      if (!current) return;
      setTranslator(next);
      show(next.lang, next.t);
    });
    return () => {
      current = false;
    };
  }, [settings.language]);
  // The microphone permission and the shortcut change in other tabs (the permission page, chrome://extensions/shortcuts); they are read again when this tab is shown.
  useEffect(() => {
    const onVisible = async () => {
      if (document.visibilityState !== "visible") return;
      setMic(await micPermission());
      setShortcut(recordingShortcut(await chrome.commands.getAll()));
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => document.removeEventListener("visibilitychange", onVisible);
  }, []);

  const actions: OptionsActions = {
    change: (change) => {
      setSettings((s) => ({ ...s, ...change }));
      void saveSettings(change);
    },
    enableMic: async () => {
      const permission = await micPermission();
      setMic(permission);
      if (permission === "granted") await saveSettings({ microphone: true });
      else if (permission === "prompt") await chrome.tabs.create({ url: chrome.runtime.getURL(PERMISSION_PAGE) });
    },
    openMicSettings: () => void chrome.tabs.create({ url: micSettingsUrl() }),
    openShortcuts: () => void chrome.tabs.create({ url: SHORTCUTS_URL }),
    openPrivacy: () => void chrome.tabs.create({ url: privacyUrl(translator.lang) }),
  };

  return <Options t={translator.t} settings={settings} micPermission={mic} shortcut={shortcut} actions={actions} />;
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
