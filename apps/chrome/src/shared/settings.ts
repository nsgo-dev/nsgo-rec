// The user's preferences, one JSON document in chrome.storage.local under the desktop app's key, settings.v1 (apps/reel/settings/settings.go). Fields the two share keep the desktop's names and choices (countdown, lastCountdown, gifFPS, gifScale, language; format adds WebM to desktop's MP4 and GIF); the rest are the extension's own. Normalize replaces anything a choice does not offer with its default, so a document from an older or newer version, or one edited by hand, never breaks the extension.

import { LANGS } from "../i18n";
import { LANGUAGE_NAMES } from "./languages";

export const SETTINGS_KEY = "settings.v1";

// What a recording captures: the current tab (tabCapture, no picker), or a window or screen the user picks in Chrome's own picker.
export type Source = "tab" | "window" | "screen";

export const SOURCES: readonly Source[] = ["tab", "window", "screen"];

// The countdown choices in seconds, as settings.Countdowns.
export const COUNTDOWNS = [0, 3, 5] as const;

// What the editor exports to: WebM, the recording's own container and the fastest; MP4 (H.264), which every player opens; or an animated GIF. Desktop Reel's format offers mp4 and gif under the same key.
export type Format = "webm" | "mp4" | "gif";

export const FORMATS: readonly Format[] = ["webm", "mp4", "gif"];

// A GIF's frame rates and sizes in percent of the recording's, as settings.GIFFPSs and settings.GIFScales.
export const GIF_FPS = [10, 15, 24] as const;
export const GIF_SCALES = [100, 75, 50, 25] as const;

// How much a recording's video may take: standard, Chrome's own MediaRecorder default, or high for sharper text and motion in bigger files. The extension's own setting; desktop Reel encodes at a quality instead.
export type Bitrate = "standard" | "high";

export const BITRATES: readonly Bitrate[] = ["standard", "high"];

// The video bits per second each tier asks MediaRecorder for.
export const VIDEO_BITS: Record<Bitrate, number> = { standard: 2_500_000, high: 8_000_000 };

// The languages the extension's pages can show, by BCP 47 tag in desktop Reel's menu order (settings.Languages); "" follows Chrome's.
export const LANGUAGES: readonly string[] = Object.keys(LANGUAGE_NAMES).filter((tag) => (LANGS as readonly string[]).includes(tag));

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
  // The format the editor starts with.
  format: Format;
  // A GIF's frames per second and size in percent, as desktop Reel's gifFPS and gifScale.
  gifFPS: number;
  gifScale: number;
  // The recording's video bitrate tier.
  bitrate: Bitrate;
  // The language the extension's pages show, one of LANGUAGES, or "" for Chrome's, as desktop Reel's language. Chrome's own words for the extension (its name, the shortcut's description) always follow Chrome's language.
  language: string;
};

export function defaults(): Settings {
  return { countdown: 3, lastCountdown: 0, source: "tab", tabAudio: true, microphone: false, format: "webm", gifFPS: 15, gifScale: 50, bitrate: "standard", language: "" };
}

const isCountdown = (v: unknown): v is number => (COUNTDOWNS as readonly unknown[]).includes(v);
const isIn = (choices: readonly number[], v: unknown): v is number => choices.includes(v as number);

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
    format: FORMATS.includes(r.format as Format) ? (r.format as Format) : d.format,
    gifFPS: isIn(GIF_FPS, r.gifFPS) ? r.gifFPS : d.gifFPS,
    gifScale: isIn(GIF_SCALES, r.gifScale) ? r.gifScale : d.gifScale,
    bitrate: BITRATES.includes(r.bitrate as Bitrate) ? (r.bitrate as Bitrate) : d.bitrate,
    language: LANGUAGES.includes(r.language as string) ? (r.language as string) : d.language,
  };
}

export async function loadSettings(): Promise<Settings & Record<string, unknown>> {
  const got = await chrome.storage.local.get(SETTINGS_KEY);
  return normalize(got[SETTINGS_KEY]);
}

// The page's saves, one after another: a save reads the stored document, merges and writes it back, so two that overlapped would both read the same document and the second would drop the first one's change.
let saving: Promise<unknown> = Promise.resolve();

// Merges change into the stored settings and returns the result. Saves from one page run in the order they were made, each reading what the one before it wrote; a failed save does not stop the ones after it.
export function saveSettings(change: Partial<Settings>): Promise<Settings> {
  const save = saving.then(async () => {
    const next = normalize({ ...(await loadSettings()), ...change });
    await chrome.storage.local.set({ [SETTINGS_KEY]: next });
    return next;
  });
  saving = save.catch(() => undefined);
  return save;
}
