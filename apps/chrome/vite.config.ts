import { crx } from "@crxjs/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import manifest from "./manifest.config.ts";

export default defineConfig({
  plugins: [react(), tailwindcss(), crx({ manifest })],
  build: {
    outDir: "dist/extension",
    emptyOutDir: true,
    // Chrome 116 is the oldest the manifest allows; top-level await in the popup needs ES2022.
    target: "chrome116",
    // Pages the manifest does not name: the offscreen document, which the worker creates, the microphone permission page, which the popup opens, and the editor, which the worker and the popup open.
    rollupOptions: {
      input: {
        offscreen: "src/offscreen/index.html",
        permission: "src/permission/index.html",
        editor: "src/editor/index.html",
      },
    },
  },
});
