// The recording shortcut as Chrome bound it. The manifest suggests Alt+Shift+E, but Chrome leaves a suggested key unbound when another extension already holds it, and the user may change or clear it in chrome://extensions/shortcuts, so the popup shows what commands.getAll reports.

export const TOGGLE_RECORDING = "toggle-recording";

// Chrome's page for changing extension shortcuts; only an extension page can open it, through chrome.tabs.create.
export const SHORTCUTS_URL = "chrome://extensions/shortcuts";

// The keys bound to toggle-recording as Chrome prints them (⌥⇧E on macOS, Alt+Shift+E elsewhere), or null when it has none.
export function recordingShortcut(commands: readonly chrome.commands.Command[]): string | null {
  const shortcut = commands.find((c) => c.name === TOGGLE_RECORDING)?.shortcut;
  return shortcut ? shortcut : null;
}
