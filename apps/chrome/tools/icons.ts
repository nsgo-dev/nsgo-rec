// Draws the extension's icons (public/icons/icon-<size>.png) from the app icon art, apps/reel/assets/Icon.png (1024×1024), as the website's tools/icons.ts does. The 48 and 128 pixel icons, for chrome://extensions and the Chrome Web Store, are the whole art, whose rounded tile fills about 80% of it as Chrome's icon guidelines ask (96 of 128 pixels, with room around it); the 16 and 32 pixel toolbar icons crop to the tile so the mark stays legible that small. Run it when the app icon changes:
//
//   bun run icons
//
// It scales with Playwright's bundled Chromium (bunx playwright install chromium) and compresses with oxipng when it is installed (brew install oxipng).
import { mkdir, readFile, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { chromium } from "playwright";

const root = join(import.meta.dir, "..");
const art = join(root, "../reel/assets/Icon.png");

// The tile spans 100–924 of the art.
const FULL = { x: 0, y: 0, size: 1024 };
const TILE = { x: 100, y: 100, size: 824 };

const ICONS = [
  { size: 16, crop: TILE },
  { size: 32, crop: TILE },
  { size: 48, crop: FULL },
  { size: 128, crop: FULL },
];

const src = `data:image/png;base64,${(await readFile(art)).toString("base64")}`;
await mkdir(join(root, "public/icons"), { recursive: true });
const browser = await chromium.launch();
try {
  const page = await browser.newPage();
  for (const icon of ICONS) {
    const dataUrl = await page.evaluate(
      async ({ src, size, crop }) => {
        const img = new Image();
        img.src = src;
        await img.decode();
        const canvas = document.createElement("canvas");
        canvas.width = canvas.height = size;
        const ctx = canvas.getContext("2d")!;
        ctx.imageSmoothingQuality = "high";
        ctx.drawImage(img, crop.x, crop.y, crop.size, crop.size, 0, 0, size, size);
        return canvas.toDataURL("image/png");
      },
      { src, size: icon.size, crop: icon.crop },
    );
    const out = join(root, "public/icons", `icon-${icon.size}.png`);
    await writeFile(out, Buffer.from(dataUrl.split(",")[1]!, "base64"));
    if (Bun.which("oxipng")) await Bun.$`oxipng --quiet --opt max --strip safe ${out}`;
    console.log(`icon-${icon.size}.png: ${(await stat(out)).size} bytes`);
  }
} finally {
  await browser.close();
}
