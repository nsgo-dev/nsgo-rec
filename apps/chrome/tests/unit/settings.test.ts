// Saving the settings against a stand-in for chrome.storage.local whose reads and writes each take a turn of the event loop, as the real one's round trips do.
import { afterAll, expect, test } from "bun:test";
import { loadSettings, saveSettings, SETTINGS_KEY } from "../../src/shared/settings";

const store: Record<string, unknown> = {};
let failNextSet = false;
const later = () => new Promise((resolve) => setTimeout(resolve, 0));
const previous = (globalThis as { chrome?: unknown }).chrome;
(globalThis as { chrome?: unknown }).chrome = {
  storage: {
    local: {
      get: async (key: string) => {
        await later();
        return key in store ? { [key]: structuredClone(store[key]) } : {};
      },
      set: async (items: Record<string, unknown>) => {
        await later();
        if (failNextSet) {
          failNextSet = false;
          throw new Error("quota");
        }
        Object.assign(store, structuredClone(items));
      },
    },
  },
};
afterAll(() => {
  (globalThis as { chrome?: unknown }).chrome = previous;
});

test("two saves of different settings made without waiting both stay", async () => {
  delete store[SETTINGS_KEY];
  const quality = saveSettings({ bitrate: "high" });
  const format = saveSettings({ format: "gif" });
  await Promise.all([quality, format]);
  expect(await loadSettings()).toMatchObject({ bitrate: "high", format: "gif" });
  expect(await format).toMatchObject({ bitrate: "high", format: "gif" });
});

test("a failed save does not stop the next one", async () => {
  delete store[SETTINGS_KEY];
  failNextSet = true;
  const failed = saveSettings({ countdown: 5 });
  const next = saveSettings({ gifFPS: 24 });
  await expect(failed).rejects.toThrow("quota");
  await next;
  expect(await loadSettings()).toMatchObject({ countdown: 3, gifFPS: 24 });
});
