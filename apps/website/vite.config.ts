import { tanstackStart } from '@tanstack/react-start/plugin/vite'
import tailwindcss from '@tailwindcss/vite'
import viteReact from '@vitejs/plugin-react'
import { execFileSync } from 'node:child_process'
import { defineConfig, type Plugin } from 'vite'
import { LANGS } from './src/i18n/langs'
import { fetchLatestRelease, type LatestRelease } from './src/release'
import { robotsTxt, sitemapXml } from './src/seo'

// The latest release, read once per build for the structured data's version and downloads (src/build-info.ts). The website workflow passes GITHUB_TOKEN. Without GitHub the site still builds, leaving the version out, so a local build works offline; CI sets REQUIRE_RELEASE so a published site never loses it.
async function readLatestRelease(): Promise<LatestRelease | null> {
  try {
    return await fetchLatestRelease(process.env.GITHUB_TOKEN)
  } catch (err) {
    if (process.env.REQUIRE_RELEASE) throw err
    console.warn(`Building without the latest release: ${err instanceof Error ? err.message : err}`)
    return null
  }
}

// The sitemap's lastmod: the later of the last commit that touched the website and the latest release, whose version and downloads the pages carry. A checkout without git history falls back to now.
function lastModified(release: LatestRelease | null) {
  let commit: string
  try {
    commit = execFileSync('git', ['log', '-1', '--format=%cI', '--', '.'], { cwd: import.meta.dirname, encoding: 'utf8' }).trim()
  } catch {
    commit = ''
  }
  const times = [commit || new Date().toISOString(), release?.publishedAt].filter((t): t is string => !!t).map((t) => new Date(t).getTime())
  return new Date(Math.max(...times)).toISOString().replace(/\.\d{3}Z$/, 'Z')
}

// robots.txt and sitemap.xml, written into the client build next to the prerendered pages and served by the dev server.
function crawlFiles(lastmod: string): Plugin {
  const files: Record<string, { body: string; type: string }> = {
    'robots.txt': { body: robotsTxt(), type: 'text/plain; charset=utf-8' },
    'sitemap.xml': { body: sitemapXml(lastmod), type: 'application/xml; charset=utf-8' },
  }
  return {
    name: 'reel-crawl-files',
    applyToEnvironment: (env) => env.name === 'client',
    generateBundle() {
      for (const [fileName, f] of Object.entries(files)) this.emitFile({ type: 'asset', fileName, source: f.body })
    },
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const f = files[(req.url ?? '').replace(/^\//, '').split('?')[0] ?? '']
        if (!f) return next()
        res.setHeader('Content-Type', f.type)
        res.end(f.body)
      })
    },
  }
}

const release = await readLatestRelease()

// Every route is prerendered to static HTML in dist/client, which the website workflow publishes to GitHub Pages.
export default defineConfig({
  server: { port: 3000 },
  define: { __REEL_RELEASE__: JSON.stringify(release) },
  plugins: [
    tailwindcss(),
    crawlFiles(lastModified(release)),
    tanstackStart({
      prerender: {
        enabled: true,
        crawlLinks: true,
        failOnError: true,
      },
      pages: [
        // One page per language: / for English, /zh/, /ja/, /pt-br/, ... for the rest.
        ...LANGS.map((l) => ({ path: l.path })),
        // Each language's privacy policy: /privacy/, /zh/privacy/, ...
        ...LANGS.map((l) => ({ path: `${l.path}privacy/` })),
        // GitHub Pages serves 404.html for every path it does not know. It is rendered from a two-segment path, which only the catch-all route matches (a single segment would be read as a language).
        { path: '/404/page/', prerender: { enabled: true, outputPath: '/404.html', crawlLinks: false } },
      ],
    }),
    viteReact(),
  ],
})
