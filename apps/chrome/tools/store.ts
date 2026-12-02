// Makes the Chrome Web Store's images (store/listing.md) from the packed extension, in English, into artifacts/store/: four 1280×800 screenshots (the popup while recording over the tab it records, the editor, the editor set to GIF, the settings page), the 440×280 small promo tile and the 128-pixel store icon. It records a real tab with the test harness, in Playwright's Chrome for Testing, so the images show the extension as it is. Run bun run build && bun run zip first.
import { copyFile, mkdir, readFile, rm } from "node:fs/promises";
import { join } from "node:path";

export type StoreImage = { file: string; width: number; height: number };

export const STORE_IMAGES: StoreImage[] = [
  { file: "screenshot-1-popup.png", width: 1280, height: 800 },
  { file: "screenshot-2-editor.png", width: 1280, height: 800 },
  { file: "screenshot-3-gif.png", width: 1280, height: 800 },
  { file: "screenshot-4-settings.png", width: 1280, height: 800 },
  { file: "promo-small.png", width: 440, height: 280 },
  { file: "icon-128.png", width: 128, height: 128 },
];

const root = join(import.meta.dir, "..");
const out = join(root, "artifacts/store");

const dataUrl = (png: Uint8Array | Buffer) => `data:image/png;base64,${Buffer.from(png).toString("base64")}`;

async function make(): Promise<void> {
  const h = await import("../tests/e2e/harness");
  const { build } = await import("./i18n");
  const en = (await build()).messages.get("en")!;
  await rm(out, { recursive: true, force: true });
  await mkdir(out, { recursive: true });
  const unpacked = await h.unpack();
  const content = h.serveContent();
  const profile = await h.newProfile();
  const l = await h.launch(unpacked.ext, profile);
  try {
    const shot = (name: string) => join(out, name);
    const extPage = async (path: string, width: number, height: number) => {
      const page = await l.ctx.newPage();
      await page.setViewportSize({ width, height });
      await page.goto(`chrome-extension://${l.id}/${path}`);
      return page;
    };

    // The popup while it records, laid over the tab being recorded where Chrome shows it, under the toolbar button.
    await h.setSettings(l, { countdown: 0, source: "tab", tabAudio: true, microphone: false });
    const tab = await l.ctx.newPage();
    await tab.setViewportSize({ width: 1280, height: 800 });
    await tab.goto(content.url);
    await h.popupClick(l, tab, "start");
    const rec = await h.waitForState(l, "four chunks", (s) => s.phase === "recording" && s.chunks >= 4, 30_000);
    const id = rec.phase === "recording" ? rec.id : "";
    const popup = await extPage("src/popup/index.html", 360, 800);
    await popup.getByTestId("stop").waitFor();
    const popupPng = await popup.locator("main").screenshot();
    await popup.close();
    const tabPng = await tab.screenshot();
    await h.popupClick(l, tab, "stop");
    await h.waitForState(l, "the recording to be kept", (s) => s.phase === "idle" && s.lastId === id);
    await (await h.editorPage(l, id)).close();
    await tab.close();
    const board = await l.ctx.newPage();
    await board.setViewportSize({ width: 1280, height: 800 });
    await board.setContent(`<!doctype html><style>body{margin:0;width:1280px;height:800px;position:relative;overflow:hidden;background:#f6fbfb}#tab{position:absolute;inset:0;width:1280px;height:800px;filter:saturate(.9)}#popup{position:absolute;top:12px;right:24px;border-radius:12px;box-shadow:0 12px 40px rgba(10,20,24,.28),0 0 0 1px rgba(10,20,24,.08)}</style><img id=tab src="${dataUrl(tabPng)}"><img id=popup src="${dataUrl(popupPng)}">`);
    await board.screenshot({ path: shot("screenshot-1-popup.png") });

    // The editor with the recording, as it opens, then set to GIF.
    const editor = await extPage(`src/editor/index.html?id=${id}`, 1280, 800);
    await editor.getByTestId("title").waitFor();
    await editor.getByTestId("format").getByRole("radio", { name: "WebM" }).click();
    await h.sleep(800);
    await editor.screenshot({ path: shot("screenshot-2-editor.png") });
    await editor.getByTestId("format").getByRole("radio", { name: "GIF" }).click();
    await h.sleep(800);
    await editor.screenshot({ path: shot("screenshot-3-gif.png") });
    await editor.close();

    const options = await extPage("src/options/index.html", 1280, 800);
    await options.getByTestId("language").waitFor();
    await options.screenshot({ path: shot("screenshot-4-settings.png") });
    await options.close();

    // The small promo tile: the icon, the name and what it does.
    const icon = await readFile(join(unpacked.ext, "icons/icon-128.png"));
    await board.setViewportSize({ width: 440, height: 280 });
    await board.setContent(`<!doctype html><style>body{margin:0;width:440px;height:280px;display:flex;flex-direction:column;justify-content:center;gap:14px;padding:0 36px;box-sizing:border-box;background:linear-gradient(135deg,#0b5e73,#094c5e);color:#fff;font-family:-apple-system,"Segoe UI",Roboto,sans-serif}h1{margin:0;font-size:34px;font-weight:650;letter-spacing:-.5px;display:flex;align-items:center;gap:14px}p{margin:0;font-size:18px;line-height:1.35;color:#d5eef0}</style><h1><img src="${dataUrl(icon)}" width=56 height=56>Reel</h1><p></p>`);
    await board.locator("p").evaluate((p, text) => (p.textContent = text), en.extDescription!);
    await board.screenshot({ path: shot("promo-small.png") });
    await board.close();
    await copyFile(join(unpacked.ext, "icons/icon-128.png"), shot("icon-128.png"));
  } finally {
    await l.close();
    content.stop();
    await rm(profile, { recursive: true, force: true });
    await unpacked.cleanup();
  }
  for (const image of STORE_IMAGES) {
    const png = await readFile(join(out, image.file));
    const size = [png.readUInt32BE(16), png.readUInt32BE(20)];
    if (size[0] !== image.width || size[1] !== image.height) throw new Error(`${image.file} is ${size.join("×")}, not ${image.width}×${image.height}`);
    console.log(`${join(out, image.file)}: ${size.join("×")}`);
  }
}

if (import.meta.main) await make();
