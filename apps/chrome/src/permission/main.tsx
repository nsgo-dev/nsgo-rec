// The microphone permission page, the only visible page that can show Chrome's microphone prompt for the extension. Allowing turns the microphone on for the next recordings; after a block it points to Chrome's site settings, the only place that undoes one.
import { StrictMode, useState } from "react";
import { createRoot } from "react-dom/client";
import "../ui/app.css";
import { loadTranslator } from "../shared/i18n";
import { micPermission, micSettingsUrl } from "../shared/mic";
import { loadSettings, saveSettings } from "../shared/settings";
import { Button } from "../ui/kit";

const [{ lang, t }, permission0] = await Promise.all([loadSettings().then((s) => loadTranslator(s.language)), micPermission()]);
document.documentElement.lang = lang;
document.title = t("permissionTitle");

function App() {
  const [permission, setPermission] = useState(permission0);
  const allow = async () => {
    // A dismissed prompt leaves the permission at "prompt" and the button in place; a block shows the way to the settings.
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true }).catch(() => null);
    if (stream) {
      for (const track of stream.getTracks()) track.stop();
      await saveSettings({ microphone: true });
    }
    setPermission(await micPermission());
  };
  return (
    <main className="mx-auto flex max-w-md flex-col gap-4 px-6 py-16">
      <header className="flex items-center gap-2.5">
        <img src="/icons/icon-48.png" alt="" width={28} height={28} />
        <h1 className="text-[17px] font-semibold tracking-tight text-ink">{t("permissionTitle")}</h1>
      </header>
      <p className="text-[14px] text-text2">{t("permissionBody")}</p>
      <div role="status" data-testid="permission" data-state={permission} className="flex flex-col items-start gap-3 text-[14px]">
        {permission === "granted" && <p className="text-ok">{t("permissionGranted")}</p>}
        {permission === "denied" && (
          <>
            <p className="text-warn-fg">{t("popupMicBlocked")}</p>
            <Button kind="primary" onClick={() => void chrome.tabs.create({ url: micSettingsUrl() })}>
              {t("popupOpenSettings")}
            </Button>
          </>
        )}
        {permission === "prompt" && (
          <Button kind="primary" onClick={() => void allow()} testId="allow">
            {t("permissionAllow")}
          </Button>
        )}
      </div>
    </main>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
