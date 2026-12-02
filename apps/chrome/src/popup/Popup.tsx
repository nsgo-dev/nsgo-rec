import type { Translate } from "../shared/i18n";

export type PopupProps = {
  t: Translate;
  // The recording shortcut as Chrome bound it, or null when it has none.
  shortcut: string | null;
  onOpenShortcuts: () => void;
};

// The toolbar popup. It holds no state of its own: closing it never affects a recording, and it reads everything again when it opens.
export function Popup({ t, shortcut, onOpenShortcuts }: PopupProps) {
  return (
    <main className="flex w-[360px] flex-col gap-3 p-4">
      <header className="flex items-center gap-2.5">
        <img src="/icons/icon-48.png" alt="" width={28} height={28} />
        <h1 className="text-[15px] font-semibold tracking-tight text-ink">{t("appName")}</h1>
      </header>
      <section className="flex items-center justify-between gap-3 rounded-s border border-line bg-card px-3.5 py-3 text-[13px]">
        {shortcut ? (
          <span className="text-text2" id="shortcut" data-testid="shortcut">
            {t("settingsShortcutLabel", { keys: shortcut })}
          </span>
        ) : (
          <span className="text-muted" id="shortcut" data-testid="shortcut">
            {t("settingsNoShortcutLabel")}
          </span>
        )}
        <button
          type="button"
          onClick={onOpenShortcuts}
          aria-describedby="shortcut"
          className="shrink-0 cursor-pointer rounded-xs px-1.5 py-0.5 font-medium text-accent hover:bg-accent-soft focus-visible:outline-2 focus-visible:outline-accent active:text-accent-pressed"
        >
          {shortcut ? t("popupChangeShortcut") : t("popupSetShortcut")}
        </button>
      </section>
    </main>
  );
}
