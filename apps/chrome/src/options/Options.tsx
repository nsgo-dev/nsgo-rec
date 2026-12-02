// The settings page (chrome://extensions › Reel › Extension options, or the popup's gear), grouped in cards as desktop Reel's settings window: the language; the countdown, sound and quality of new recordings; the format and GIF options the editor starts with; the recording shortcut; and the privacy policy. Every change is saved at once into settings.v1, which the popup, the worker and the editor read.
import type { ReactNode } from "react";
import type { Translate } from "../shared/i18n";
import { LANGUAGE_NAMES } from "../shared/languages";
import { BITRATES, COUNTDOWNS, FORMATS, GIF_FPS, GIF_SCALES, LANGUAGES, type Bitrate, type Format, type Settings } from "../shared/settings";
import { Button, Segmented, Switch } from "../ui/kit";

export type OptionsActions = {
  change: (change: Partial<Settings>) => void;
  // Turning the microphone on: asks for the permission first when the extension has none, as the popup does.
  enableMic: () => void;
  openMicSettings: () => void;
  openShortcuts: () => void;
  openPrivacy: () => void;
};

export type OptionsProps = {
  t: Translate;
  settings: Settings;
  micPermission: PermissionState;
  // The recording shortcut as Chrome bound it, or null when it has none.
  shortcut: string | null;
  actions: OptionsActions;
};

const FORMAT_NAMES: Record<Format, string> = { webm: "WebM", mp4: "MP4", gif: "GIF" };

export function Options({ t, settings, micPermission, shortcut, actions }: OptionsProps) {
  const countdowns = COUNTDOWNS.map((n) => ({ value: n as number, label: n === 0 ? t("settingsCountdownOff") : t("settingsSeconds", { seconds: n }) }));
  const qualities: { value: Bitrate; label: string }[] = BITRATES.map((b) => ({ value: b, label: b === "high" ? t("optionsQualityHigh") : t("optionsQualityStandard") }));
  return (
    <main className="mx-auto flex max-w-[640px] flex-col gap-5 px-6 py-10">
      <header className="flex items-center gap-2.5">
        <img src="/icons/icon-48.png" alt="" width={28} height={28} />
        <h1 className="text-[17px] font-semibold tracking-tight text-ink">{t("settingsTitle")}</h1>
      </header>

      <Group title={t("settingsGeneral")} id="general">
        <Row label={t("settingsLanguage")} htmlFor="language">
          <select
            id="language"
            data-testid="language"
            value={settings.language}
            onChange={(e) => actions.change({ language: e.currentTarget.value })}
            className="h-9 max-w-full cursor-pointer rounded-s border border-border bg-card px-2.5 text-[13px] text-ink focus-visible:outline-2 focus-visible:outline-accent"
          >
            <option value="">{t("optionsLanguageChrome")}</option>
            {LANGUAGES.map((tag) => (
              <option key={tag} value={tag} lang={tag}>
                {LANGUAGE_NAMES[tag] ?? tag}
              </option>
            ))}
          </select>
        </Row>
      </Group>

      <Group title={t("optionsRecording")} id="recording">
        <Row label={t("settingsCountdown")}>
          <Segmented label={t("settingsCountdown")} value={settings.countdown} options={countdowns} onChange={(countdown) => actions.change({ countdown })} testId="countdown" fit />
        </Row>
        <Switch label={t("optionsAudio")} checked={settings.tabAudio} onChange={(tabAudio) => actions.change({ tabAudio })} testId="tab-audio" />
        <Switch label={t("popupMicrophone")} checked={settings.microphone && micPermission === "granted"} onChange={(on) => (on ? actions.enableMic() : actions.change({ microphone: false }))} testId="microphone" />
        {micPermission === "denied" && (
          <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 px-1 pb-1 text-[12px] text-warn-fg">
            <span>{t("popupMicBlocked")}</span>
            <Button kind="link" onClick={actions.openMicSettings}>
              {t("popupOpenSettings")}
            </Button>
          </div>
        )}
        <Row label={t("optionsQuality")} sub={t("optionsQualitySub")}>
          <Segmented label={t("optionsQuality")} value={settings.bitrate} options={qualities} onChange={(bitrate) => actions.change({ bitrate })} testId="bitrate" fit />
        </Row>
      </Group>

      <Group title={t("settingsSaving")} id="saving">
        <Row label={t("settingsFormat")}>
          <Segmented label={t("settingsFormat")} value={settings.format} options={FORMATS.map((f) => ({ value: f, label: FORMAT_NAMES[f] }))} onChange={(format) => actions.change({ format })} testId="format" fit />
        </Row>
        <Row label={t("settingsGIFFPS")}>
          <Segmented label={t("settingsGIFFPS")} value={settings.gifFPS} options={GIF_FPS.map((v) => ({ value: v as number, label: t("settingsFPS", { fps: v }) }))} onChange={(gifFPS) => actions.change({ gifFPS })} testId="gif-fps" fit />
        </Row>
        <Row label={t("settingsGIFSize")}>
          <Segmented label={t("settingsGIFSize")} value={settings.gifScale} options={GIF_SCALES.map((v) => ({ value: v as number, label: t("gifScale", { scale: v / 100 }) }))} onChange={(gifScale) => actions.change({ gifScale })} testId="gif-scale" fit />
        </Row>
      </Group>

      <Group title={t("settingsShortcut")} id="shortcut-group">
        <Row label={t("settingsStartStop")} sub={shortcut ?? t("settingsNoShortcutLabel")} subId="shortcut">
          <Button kind="link" onClick={actions.openShortcuts} describedBy="shortcut" testId="change-shortcut">
            {shortcut ? t("popupChangeShortcut") : t("popupSetShortcut")}
          </Button>
        </Row>
      </Group>

      <Group title={t("settingsAbout")} id="about">
        <Row label={t("optionsPrivacy")} labelId="privacy-label" sub={t("optionsPrivacySub")} subId="privacy-sub">
          {/* The site's address, which is not translated, says where the link goes. Its name is the row's label followed by that address, so the words on screen stay part of it for speech control. */}
          <Button kind="link" onClick={actions.openPrivacy} id="privacy-link" labelledBy="privacy-label privacy-link" describedBy="privacy-sub" testId="privacy">
            reel.nsgo.dev
          </Button>
        </Row>
      </Group>
    </main>
  );
}

function Group({ title, id, children }: { title: string; id: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-1.5">
      <h2 id={id} className="px-1 text-[12px] font-semibold text-muted">
        {title}
      </h2>
      <div className="flex flex-col gap-1 rounded-m border border-line bg-card p-3">{children}</div>
    </section>
  );
}

// A setting's row: its label (and a second line) on the left, its control on the right, which moves under the label when the two do not fit side by side.
function Row({ label, labelId, sub, subId, htmlFor, children }: { label: string; labelId?: string; sub?: string; subId?: string; htmlFor?: string; children: ReactNode }) {
  return (
    <div className="flex min-h-11 flex-wrap items-center justify-between gap-x-4 gap-y-2 px-1 py-1">
      <div className="flex min-w-0 flex-col">
        {htmlFor ? (
          <label htmlFor={htmlFor} className="text-[13px] text-ink">
            {label}
          </label>
        ) : (
          <span id={labelId} className="text-[13px] text-ink">
            {label}
          </span>
        )}
        {sub && (
          <span id={subId} className="text-[12px] text-muted">
            {sub}
          </span>
        )}
      </div>
      <div className="flex max-w-full shrink-0 justify-end">{children}</div>
    </div>
  );
}
