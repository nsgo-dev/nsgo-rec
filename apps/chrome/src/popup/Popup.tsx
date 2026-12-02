import { classify, ERROR_KEYS } from "../shared/errors";
import type { Translate } from "../shared/i18n";
import { interruptedMs, title, type Entry } from "../shared/recordings";
import { COUNTDOWNS, type Settings, type Source } from "../shared/settings";
import type { RecError, RecState } from "../shared/state";
import { clock, relativeTime } from "../shared/time";
import { Button, Segmented, Switch } from "../ui/kit";

export type PopupActions = {
  start: () => void;
  stop: () => void;
  discard: () => void;
  undo: () => void;
  changeSettings: (change: Partial<Settings>) => void;
  // Turning the microphone on: asks for the permission first when the extension has none.
  enableMic: () => void;
  openMicSettings: () => void;
  recover: (id: string) => void;
  // Discards a cut-off recording; it is deleted once the Undo window has passed, unless unforget brings it back.
  forget: (entry: Entry) => void;
  unforget: (id: string) => void;
  openShortcuts: () => void;
  // Opens the settings page.
  openSettings: () => void;
  // Opens a recent recording in the editor.
  open: (id: string) => void;
};

export type PopupProps = {
  t: Translate;
  state: RecState;
  settings: Settings;
  // The extension's microphone permission as navigator.permissions reports it.
  micPermission: PermissionState;
  // Recordings cut off by a crash, newest first.
  interrupted: readonly Entry[];
  // The recordings kept last, newest first, at most three.
  recent: readonly Entry[];
  // The cut-off recording discarded last, while its Undo window lasts.
  forgotten: { id: string; durationMs: number } | null;
  // The recording shortcut as Chrome bound it, or null when it has none.
  shortcut: string | null;
  // Now, in milliseconds since the epoch, for the recording's time.
  now: number;
  actions: PopupActions;
};

// The toolbar popup. It holds no state of its own: closing it never affects a recording, and it shows the state the worker keeps in storage.session whenever it is open.
export function Popup(p: PopupProps) {
  const { t, state } = p;
  return (
    <main className="flex w-[360px] flex-col gap-3 p-4">
      <header className="flex items-center gap-2.5">
        <img src="/icons/icon-48.png" alt="" width={28} height={28} />
        <h1 className="flex-1 text-[15px] font-semibold tracking-tight text-ink">{t("appName")}</h1>
        <button
          type="button"
          onClick={p.actions.openSettings}
          aria-label={t("panelSettings")}
          title={t("panelSettings")}
          data-testid="settings"
          className="flex size-8 cursor-pointer items-center justify-center rounded-s text-muted hover:bg-hover-tint hover:text-ink focus-visible:outline-2 focus-visible:outline-accent"
        >
          <svg aria-hidden width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
            <circle cx="12" cy="12" r="3" />
            <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z" />
          </svg>
        </button>
      </header>
      {state.phase === "idle" ? <Idle {...p} state={state} /> : <Active {...p} />}
      <section className="flex items-center justify-between gap-3 rounded-s border border-line bg-card px-3.5 py-3 text-[13px]">
        {p.shortcut ? (
          <span className="text-text2" id="shortcut" data-testid="shortcut">
            {t("settingsShortcutLabel", { keys: p.shortcut })}
          </span>
        ) : (
          <span className="text-muted" id="shortcut" data-testid="shortcut">
            {t("settingsNoShortcutLabel")}
          </span>
        )}
        <Button kind="link" onClick={p.actions.openShortcuts} describedBy="shortcut" testId="shortcut-link">
          {p.shortcut ? t("popupChangeShortcut") : t("popupSetShortcut")}
        </Button>
      </section>
    </main>
  );
}

function Idle({ t, state, settings, micPermission, interrupted, forgotten, recent, now, actions }: PopupProps & { state: Extract<RecState, { phase: "idle" }> }) {
  const sources: { value: Source; label: string }[] = [
    { value: "tab", label: t("popupSourceTab") },
    { value: "window", label: t("modeWindow") },
    { value: "screen", label: t("modeScreen") },
  ];
  const countdowns = COUNTDOWNS.map((n) => ({ value: n as number, label: n === 0 ? t("settingsCountdownOff") : t("settingsSeconds", { seconds: n }) }));
  const micOn = settings.microphone && micPermission === "granted";
  return (
    <>
      {forgotten && (
        <section className="flex items-center justify-between gap-3 rounded-s border border-line bg-card px-3.5 py-3 text-[13px]" data-testid="forgotten">
          <span className="text-text2" role="status">
            {t("noticeDiscarded", { duration: clock(forgotten.durationMs) })}
          </span>
          <Button kind="link" onClick={() => actions.unforget(forgotten.id)} testId="unforget">
            {t("noticeUndo")}
          </Button>
        </section>
      )}
      {interrupted.map((e) => (
        <section key={e.id} data-testid="interrupted" className="flex flex-col gap-2.5 rounded-s bg-warn-bg px-3.5 py-3 text-[13px] text-ink">
          <p id={`interrupted-${e.id}`}>{t("popupInterrupted", { duration: clock(interruptedMs(e)) })}</p>
          <div className="flex justify-end gap-2">
            <Button onClick={() => actions.forget(e)} testId="forget" describedBy={`interrupted-${e.id}`}>
              {t("menuDiscard")}
            </Button>
            <Button kind="primary" onClick={() => actions.recover(e.id)} testId="recover" describedBy={`interrupted-${e.id}`}>
              {t("popupRecover")}
            </Button>
          </div>
        </section>
      ))}
      <section className="flex flex-col gap-3 rounded-s border border-line bg-card p-3.5">
        <Segmented label={t("panelModeLabel")} value={settings.source} options={sources} onChange={(source) => actions.changeSettings({ source })} testId="source" />
        <div className="flex flex-col">
          <Switch label={settings.source === "tab" ? t("popupTabAudio") : t("popupSystemAudio")} checked={settings.tabAudio} onChange={(tabAudio) => actions.changeSettings({ tabAudio })} testId="tab-audio" />
          <Switch label={t("popupMicrophone")} checked={micOn} onChange={(on) => (on ? actions.enableMic() : actions.changeSettings({ microphone: false }))} testId="microphone" />
          {micPermission === "denied" && (
            <div className="flex items-center justify-between gap-3 px-1 pb-1 text-[12px] text-warn-fg">
              <span>{t("popupMicBlocked")}</span>
              <Button kind="link" onClick={actions.openMicSettings}>
                {t("popupOpenSettings")}
              </Button>
            </div>
          )}
        </div>
        <div className="flex items-center justify-between gap-3">
          <span className="text-[13px] text-text2">{t("settingsCountdown")}</span>
          <div className="w-44">
            <Segmented label={t("settingsCountdown")} value={settings.countdown} options={countdowns} onChange={(countdown) => actions.changeSettings({ countdown })} testId="countdown" />
          </div>
        </div>
      </section>
      {state.error && (
        <p role="alert" data-testid="error" className="rounded-s bg-warn-bg px-3.5 py-2.5 text-[13px] text-warn-fg">
          {errorText(t, state.error)}
        </p>
      )}
      <Button kind="rec" className="h-10" onClick={actions.start} testId="start">
        {t("panelRecord")}
      </Button>
      {recent.length > 0 && <Recent t={t} recent={recent} now={now} open={actions.open} />}
    </>
  );
}

// Why the last recording failed: too little space to start, a failure with words of its own (permission, page, disk full, encoder), else the browser's own message.
export function errorText(t: Translate, e: RecError): string {
  if (e.kind === "space") return t("popupNoSpace");
  const kind = classify(e.detail);
  return kind ? t(ERROR_KEYS[kind]) : t("errorRecord", { detail: e.detail });
}

// The recordings kept last, as desktop Reel's quick panel lists them: each opens in the editor.
function Recent({ t, recent, now, open }: { t: Translate; recent: readonly Entry[]; now: number; open: (id: string) => void }) {
  return (
    <section className="flex flex-col gap-1" aria-labelledby="recent" data-testid="recent">
      <h2 id="recent" className="px-1 text-[12px] font-semibold text-muted">
        {t("panelRecent")}
      </h2>
      <ul className="flex flex-col overflow-hidden rounded-s border border-line bg-card">
        {recent.map((e) => (
          <li key={e.id} className="border-line not-first:border-t">
            <button type="button" onClick={() => open(e.id)} data-testid="recent-item" className="flex w-full cursor-pointer flex-col items-start gap-0.5 px-3.5 py-2 text-left hover:bg-hover-tint focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent">
              <span className="w-full truncate text-[13px] font-medium text-ink">{title(e)}</span>
              <span className="font-mono text-[11px] text-muted">{t("panelRecentMeta", { duration: clock(e.meta?.durationMs ?? 0), when: relativeTime(t, now, e.meta?.createdAt ?? 0) })}</span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}

function Active({ t, state, now, actions }: PopupProps) {
  const card = "flex flex-col gap-3 rounded-s border border-line bg-card p-3.5";
  switch (state.phase) {
    case "starting":
    case "countdown":
      return (
        <section className={card} data-testid="countdown">
          <p className="text-[15px] font-medium text-ink" role="status">
            {state.phase === "countdown" ? t("popupCountdown", { seconds: state.left }) : t("hudStarting")}
          </p>
          <Button onClick={actions.stop} testId="cancel">
            {t("cancel")}
          </Button>
        </section>
      );
    case "recording":
      return (
        <section className={card} data-testid="recording">
          <div className="flex items-center gap-2.5" role="timer" aria-label={t("hudRecording")}>
            <span aria-hidden className="size-2.5 animate-pulse rounded-full bg-rec-dot" />
            <span className="font-mono text-[22px] font-medium tabular-nums text-ink" data-testid="clock">
              {clock(now - state.startedAt)}
            </span>
          </div>
          {state.mic === "unavailable" && <p className="text-[12px] text-warn-fg" data-testid="mic-unavailable">{t("popupMicUnavailable")}</p>}
          <div className="grid grid-cols-2 gap-2">
            <Button onClick={actions.discard} testId="discard">
              {t("menuDiscard")}
            </Button>
            <Button kind="rec" className="h-9" onClick={actions.stop} testId="stop">
              {t("menuStop")}
            </Button>
          </div>
        </section>
      );
    case "finalizing":
      return (
        <section className={card}>
          <p className="text-[13px] text-text2" role="status">
            {t("hudStopping")}
          </p>
        </section>
      );
    case "discarded":
      return (
        <section className="flex items-center justify-between gap-3 rounded-s border border-line bg-card px-3.5 py-3 text-[13px]" data-testid="discarded">
          <span className="text-text2" role="status">
            {t("noticeDiscarded", { duration: clock(state.durationMs) })}
          </span>
          <Button kind="link" onClick={actions.undo} testId="undo">
            {t("noticeUndo")}
          </Button>
        </section>
      );
    case "idle":
      return null;
  }
}
