// Draws the web app manifest's icons (public/site.webmanifest) from the app icon art, apps/reel/assets/Icon.png (1024×1024): icon-192.png and icon-512.png are the whole icon, and icon-maskable-192.png and icon-maskable-512.png crop it to its full-bleed square so the mark sits inside the maskable safe zone (the centre 80% circle) with the tile's colour to every edge. Run it when the app icon changes:
//
//   bun run icons
//
// It scales with Playwright's bundled Chromium (bunx playwright install chromium) and compresses with oxipng when it is installed (brew install oxipng).
import { readFile, stat, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { chromium } from 'playwright'

const root = join(import.meta.dirname, '..')
const art = join(root, '../reel/assets/Icon.png')

// The tile spans 100–924 with rounded corners; 160–864 stays inside them, and the 412px mark is 58% of it.
const FULL = { x: 0, y: 0, size: 1024 }
const BLEED = { x: 160, y: 160, size: 704 }

const icons = [
  { file: 'icon-192.png', size: 192, crop: FULL },
  { file: 'icon-512.png', size: 512, crop: FULL },
  { file: 'icon-maskable-192.png', size: 192, crop: BLEED },
  { file: 'icon-maskable-512.png', size: 512, crop: BLEED },
]

const src = `data:image/png;base64,${(await readFile(art)).toString('base64')}`
const browser = await chromium.launch()
try {
  const page = await browser.newPage()
  for (const icon of icons) {
    const dataUrl = await page.evaluate(
      async ({ src, size, crop }) => {
        const img = new Image()
        img.src = src
        await img.decode()
        const canvas = document.createElement('canvas')
        canvas.width = canvas.height = size
        const ctx = canvas.getContext('2d')!
        ctx.imageSmoothingQuality = 'high'
        ctx.drawImage(img, crop.x, crop.y, crop.size, crop.size, 0, 0, size, size)
        return canvas.toDataURL('image/png')
      },
      { src, size: icon.size, crop: icon.crop },
    )
    const out = join(root, 'public', icon.file)
    await writeFile(out, Buffer.from(dataUrl.split(',')[1]!, 'base64'))
    if (Bun.which('oxipng')) await Bun.$`oxipng --quiet --opt max --strip safe ${out}`
    console.log(`${icon.file}: ${(await stat(out)).size} bytes`)
  }
} finally {
  await browser.close()
}
