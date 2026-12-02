import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "../ui/app.css";
import { loadTranslator } from "../shared/i18n";
import { recordingShortcut, SHORTCUTS_URL } from "../shared/shortcut";
import { Popup } from "./Popup";

const [{ lang, t }, commands] = await Promise.all([loadTranslator(), chrome.commands.getAll()]);
document.documentElement.lang = lang;
document.title = t("appName");

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Popup t={t} shortcut={recordingShortcut(commands)} onOpenShortcuts={() => void chrome.tabs.create({ url: SHORTCUTS_URL })} />
  </StrictMode>,
);
