// The user's preferences, one JSON document in chrome.storage.local under the desktop app's key, settings.v1 (apps/reel/settings/settings.go). Fields the two share keep the desktop's names and choices (countdown, lastCountdown); the rest are the extension's own. Normalize replaces anything a choice does not offer with its default, so a document from an older or newer version, or one edited by hand, never breaks the extension.

export const SETTINGS_KEY = "settings.v1";

// What a recording captures: the current tab (tabCapture, no picker), or a window or screen the user picks in Chrome's own picker.
export type Source = "tab" | "window" | "screen";

export const SOURCES: readonly Source[] = ["tab", "window", "screen"];

// The countdown choices in seconds, as settings.Countdowns.
export const COUNTDOWNS = [0, 3, 5] as const;

export type Settings = {
  // Seconds counted down on the toolbar badge before recording starts: 0, 3 or 5.
  countdown: number;
  // The countdown before it was turned off, which turning it on again restores; 0 when it was never turned off.
  lastCountdown: number;
  // The source the popup chose last, which Start and the shortcut record.
  source: Source;
  // Record the tab's sound (a tab source) or the system's sound when the picker offers it (a window or screen).
  tabAudio: boolean;
  // Mix in the microphone; needs the permission the permission page asks for.
  microphone: boolean;
};

export function defaults(): Settings {
  return { countdown: 3, lastCountdown: 0, source: "tab", tabAudio: true, microphone: false };
}

const isCountdown = (v: unknown): v is number => (COUNTDOWNS as readonly unknown[]).includes(v);

// Every field of raw that a choice offers, the default for the rest; keys this version does not know are kept, so an older extension never drops a newer one's settings.
export function normalize(raw: unknown): Settings & Record<string, unknown> {
  const d = defaults();
  const r = raw && typeof raw === "object" && !Array.isArray(raw) ? (raw as Record<string, unknown>) : {};
  return {
    ...r,
    countdown: isCountdown(r.countdown) ? r.countdown : d.countdown,
    lastCountdown: isCountdown(r.lastCountdown) ? r.lastCountdown : 0,
    source: SOURCES.includes(r.source as Source) ? (r.source as Source) : d.source,
    tabAudio: typeof r.tabAudio === "boolean" ? r.tabAudio : d.tabAudio,
    microphone: typeof r.microphone === "boolean" ? r.microphone : d.microphone,
  };
}

export async function loadSettings(): Promise<Settings & Record<string, unknown>> {
  const got = await chrome.storage.local.get(SETTINGS_KEY);
  return normalize(got[SETTINGS_KEY]);
}

// Merges change into the stored settings and returns the result.
export async function saveSettings(change: Partial<Settings>): Promise<Settings> {
  const next = normalize({ ...(await loadSettings()), ...change });
  await chrome.storage.local.set({ [SETTINGS_KEY]: next });
  return next;
}
