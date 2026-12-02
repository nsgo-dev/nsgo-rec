import { DICTS, LANGS, LANG_INFO, REPO_URL, SITE_URL, privacyPath, type Lang } from './i18n'
import type { LatestRelease } from './release'

// Search engine and link preview data shared by the page heads (head.ts), the build's sitemap.xml and robots.txt (vite.config.ts) and the checks in tools/check-seo.ts. Everything here is computed from the language list and the dictionaries, so a new language gets its sitemap entry, alternates, preview image path and structured data without another list to update.

export const OG_IMAGE = { width: 1200, height: 630, type: 'image/png' } as const

// Each language's preview image, rendered from its hero by tools/og.ts.
export function ogImagePath(lang: Lang) {
  return `/og/${lang}.png`
}

export const ROBOTS_INDEX = 'index, follow, max-image-preview:large'

export const ORGANIZATION_ID = `${SITE_URL}/#organization`
export const WEBSITE_ID = `${SITE_URL}/#website`
export const APP_ID = `${SITE_URL}/#app`

const LICENSE_URL = 'https://www.apache.org/licenses/LICENSE-2.0'
const SCREENSHOTS = ['/shots/editor-default.png', '/shots/tray-panel-default.png', '/shots/hud-bar-bottom.png']

// What Reel runs on today; keep in step with the hero's platform line and the download section.
const OPERATING_SYSTEMS = 'macOS 15 or later, Windows 10 (2004) or later, Linux'
const PROCESSORS = 'Apple silicon (macOS), x64 (Windows, Linux)'

// The installers of the release, or its page when none of them matched.
function downloadUrls(release: LatestRelease) {
  const urls = Object.values(release.assets).flatMap((a) => (a ? [a.url] : []))
  return urls.length ? urls : [release.pageUrl]
}

// One JSON-LD graph per language page: the app, the site, the organization behind them and the page's FAQ, in the page's language. Every fact in it is one the page states. release is the latest release when the site was built, or null when there was none or GitHub could not be reached; then the app's version is left out and the download points at the latest release's page.
export function structuredData(lang: Lang, release: LatestRelease | null) {
  const t = DICTS[lang]
  const info = LANG_INFO[lang]
  const url = SITE_URL + info.path
  return {
    '@context': 'https://schema.org',
    '@graph': [
      {
        '@type': 'Organization',
        '@id': ORGANIZATION_ID,
        name: 'nsgo-dev',
        alternateName: 'NSGo',
        url: 'https://nsgo.dev',
        logo: { '@type': 'ImageObject', url: 'https://nsgo.dev/icon.png', width: 256, height: 256 },
        sameAs: ['https://github.com/nsgo-dev'],
      },
      {
        '@type': 'WebSite',
        '@id': WEBSITE_ID,
        name: 'Reel',
        url: SITE_URL + LANG_INFO.en.path,
        inLanguage: LANGS.map((l) => l.htmlLang),
        publisher: { '@id': ORGANIZATION_ID },
      },
      {
        '@type': 'SoftwareApplication',
        '@id': APP_ID,
        name: 'Reel',
        description: t.meta.description,
        url,
        applicationCategory: 'MultimediaApplication',
        operatingSystem: OPERATING_SYSTEMS,
        processorRequirements: PROCESSORS,
        offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
        isAccessibleForFree: true,
        license: LICENSE_URL,
        image: SITE_URL + ogImagePath(lang),
        screenshot: SCREENSHOTS.map((s) => SITE_URL + s),
        ...(release ? { softwareVersion: release.version.replace(/^v/, ''), releaseNotes: release.pageUrl, downloadUrl: downloadUrls(release) } : { downloadUrl: `${REPO_URL}/releases/latest` }),
        author: { '@id': ORGANIZATION_ID },
        publisher: { '@id': ORGANIZATION_ID },
      },
      {
        '@type': 'FAQPage',
        '@id': `${url}#faq`,
        url,
        inLanguage: info.htmlLang,
        isPartOf: { '@id': WEBSITE_ID },
        mainEntity: t.faq.items.map(([q, a]) => ({ '@type': 'Question', name: q, acceptedAnswer: { '@type': 'Answer', text: a } })),
      },
    ],
  }
}

function xmlEscape(s: string) {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

// The site's pages, each in every language: the language pages and their privacy policies, by path.
export const SITEMAP_PAGES: readonly ((lang: Lang) => string)[] = [(lang) => LANG_INFO[lang].path, privacyPath]

// Every language page and privacy policy with its hreflang alternates, as the page heads list them. lastmod is a W3C datetime. The 404 page is not a page to list.
export function sitemapXml(lastmod: string) {
  const urls = SITEMAP_PAGES.flatMap((path) => {
    const alternates = [...LANGS.map((l) => ({ hreflang: l.htmlLang, href: SITE_URL + path(l.code) })), { hreflang: 'x-default', href: SITE_URL + path('en') }]
    const links = alternates.map((a) => `    <xhtml:link rel="alternate" hreflang="${a.hreflang}" href="${xmlEscape(a.href)}"/>`).join('\n')
    return LANGS.map((l) => `  <url>\n    <loc>${xmlEscape(SITE_URL + path(l.code))}</loc>\n    <lastmod>${lastmod}</lastmod>\n${links}\n  </url>`)
  }).join('\n')
  return `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n${urls}\n</urlset>\n`
}

export function robotsTxt() {
  return `User-agent: *\nAllow: /\n\nSitemap: ${SITE_URL}/sitemap.xml\n`
}
