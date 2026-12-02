import { expect, test } from "bun:test";
import { recordingShortcut } from "../../src/shared/shortcut";

test("the recording shortcut is the one Chrome bound, or null", () => {
  expect(recordingShortcut([{ name: "_execute_action", shortcut: "" }, { name: "toggle-recording", shortcut: "⌥⇧E", description: "" }])).toBe("⌥⇧E");
  // Chrome reports an unbound command with an empty shortcut, as when another extension already holds the suggested key.
  expect(recordingShortcut([{ name: "toggle-recording", shortcut: "" }])).toBeNull();
  expect(recordingShortcut([])).toBeNull();
});
