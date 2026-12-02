// Renders each language's Open Graph image, public/og/<lang>.png at 1200×630, from that language's prerendered hero, and copies the English one to public/og.png for links that still point there. Run it after the hero or a translation changes:
//
//   bun run build && bun run og
//
// It serves dist/client, opens every language page in Playwright's bundled Chromium (bunx playwright install chromium) at 1200×630 with reduced motion, so the hero shows its settled state, in the page's locale, so no language hint covers it, and compresses each image with oxipng when it is installed (brew install oxipng). Fonts are the system's, so render on macOS, where the site's CJK and Thai fonts are present.
import { existsSync } from 'node:fs'
import { copyFile, mkdir, stat } from 'node:fs/promises'
import { join, normalize } from 'node:path'
import { chromium } from 'playwright'
import { LANGS } from '../src/i18n/langs'
import { OG_IMAGE, ogImagePath } from '../src/seo'

const root = join(import.meta.dirname, '..')
const dist = join(root, 'dist/client')
const pub = join(root, 'public')

if (!existsSync(join(dist, 'index.html'))) {
  console.error('dist/client has no build: run bun run build first')
  process.exit(1)
}

const server = Bun.serve({
  port: 0,
  async fetch(req) {
    const path = normalize(decodeURIComponent(new URL(req.url).pathname))
    const file = Bun.file(join(dist, path.endsWith('/') ? `${path}index.html` : path))
    return (await file.exists()) ? new Response(file) : new Response('not found', { status: 404 })
  },
})

const browser = await chromium.launch()
try {
  await mkdir(join(pub, 'og'), { recursive: true })
  for (const lang of LANGS) {
    // The hero's text must end inside the image, with the platform line as its last row. A translation that wraps to more lines is rendered on a proportionally larger page scaled down to the same 1200×630, so it shows whole at a slightly smaller size.
    let context
    for (const scale of [1, 1.1, 1.2, 1.3]) {
      context = await browser.newContext({
        viewport: { width: Math.round(OG_IMAGE.width * scale), height: Math.round(OG_IMAGE.height * scale) },
        deviceScaleFactor: 1 / scale,
        reducedMotion: 'reduce',
        locale: lang.htmlLang,
      })
      const page = await context.newPage()
      await page.goto(new URL(lang.path, server.url).href, { waitUntil: 'networkidle' })
      await page.evaluate(() => document.fonts.ready)
      const bottom = await page.locator('#top h1 + p + div + div').evaluate((el) => el.getBoundingClientRect().bottom)
      if (bottom <= OG_IMAGE.height * scale - 24) break
      await context.close()
      context = undefined
    }
    if (!context) throw new Error(`${lang.code}: the hero's text does not fit the image`)
    const out = join(pub, ogImagePath(lang.code))
    await context.pages()[0]!.screenshot({ path: out, type: 'png' })
    await context.close()
    if (Bun.which('oxipng')) await Bun.$`oxipng --quiet --opt max --strip safe ${out}`
    console.log(`${lang.code}: ${(await stat(out)).size} bytes`)
  }
  if (!Bun.which('oxipng')) console.warn('oxipng is not installed: the images are not compressed (brew install oxipng)')
  await copyFile(join(pub, ogImagePath('en')), join(pub, 'og.png'))
} finally {
  await browser.close()
  server.stop(true)
}
