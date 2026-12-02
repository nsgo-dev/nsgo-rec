// The extension's manifest (Manifest V3), built by CRXJS into dist/manifest.json. Its words come from public/_locales, which tools/i18n.ts generates. The permissions are the ones ARCHITECTURE.md's Chrome extension section settles; tests/unit/manifest.test.ts keeps them to that list.
import { defineManifest } from "@crxjs/vite-plugin";
import pkg from "./package.json" with { type: "json" };

export const PERMISSIONS = ["offscreen", "tabCapture", "activeTab", "storage", "unlimitedStorage", "downloads"] as const;

export default defineManifest({
  manifest_version: 3,
  // "Reel - Screen Recorder": the name in the Chrome Web Store and Chrome's extension list, where "Reel" alone says nothing about what it does; the toolbar's tooltip and the pages keep "Reel".
  name: "__MSG_extName__",
  short_name: "__MSG_appName__",
  description: "__MSG_extDescription__",
  version: pkg.version,
  default_locale: "en",
  minimum_chrome_version: "116",
  icons: {
    16: "icons/icon-16.png",
    32: "icons/icon-32.png",
    48: "icons/icon-48.png",
    128: "icons/icon-128.png",
  },
  action: {
    default_title: "__MSG_appName__",
    default_popup: "src/popup/index.html",
    default_icon: { 16: "icons/icon-16.png", 32: "icons/icon-32.png" },
  },
  options_ui: { page: "src/options/index.html", open_in_tab: true },
  background: { service_worker: "src/background/index.ts", type: "module" },
  // Alt+Shift+R would clash with desktop Reel's global shortcut and Chrome's reading mode on Windows and Linux; Alt+Shift+E is free on all three (ARCHITECTURE.md, Chrome extension, 6).
  commands: {
    "toggle-recording": {
      suggested_key: { default: "Alt+Shift+E" },
      description: "__MSG_cmdToggleRecording__",
    },
  },
  permissions: [...PERMISSIONS],
});
