// Checks the built site in dist/client for what search engines and link previews read, and exits non-zero on any failure:
//
//   bun run build && bun run check:seo
//
// Every language page and its privacy policy. The language pages: title, description within snippet length, robots, canonical, hreflang alternates for every language plus x-default, Open Graph and Twitter tags pointing at that language's own 1200×630 PNG, and one JSON-LD graph whose SoftwareApplication, FAQPage, WebSite and Organization carry the properties Google documents (developers.google.com/search/docs/appearance/structured-data/software-app and /faqpage), with the FAQ matching the page's visible questions and answers. Also the 404 page (noindex, no structured data), robots.txt, sitemap.xml and the web app manifest. With REQUIRE_RELEASE set, as in CI, the app's version and downloads must be present.
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { DICTS, LANGS, LANG_INFO, SITE_URL, privacyPath } from '../src/i18n'
import { OG_IMAGE, ROBOTS_INDEX, SITEMAP_PAGES, ogImagePath } from '../src/seo'

const root = join(import.meta.dirname, '..')
const dist = join(root, 'dist/client')
const DESCRIPTION_MAX = 160

const failures: string[] = []
const notes: string[] = []
function check(ok: unknown, message: string) {
  if (!ok) failures.push(message)
}

function read(path: string) {
  return readFileSync(join(dist, path), 'utf8')
}

function decode(s: string) {
  return s
    .replace(/&#x([0-9a-f]+);/gi, (_, h: string) => String.fromCodePoint(parseInt(h, 16)))
    .replace(/&#(\d+);/g, (_, d: string) => String.fromCodePoint(Number(d)))
    .replace(/&quot;/g, '"')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&amp;/g, '&')
}

function attrs(tag: string) {
  const out: Record<string, string> = {}
  for (const m of tag.matchAll(/([a-zA-Z:-]+)="([^"]*)"/g)) out[m[1]!.toLowerCase()] = decode(m[2]!)
  return out
}

function tags(html: string, name: string) {
  return [...html.matchAll(new RegExp(`<${name}\\b[^>]*>`, 'g'))].map((m) => attrs(m[0]))
}

function meta(html: string, key: string) {
  return tags(html, 'meta').filter((m) => m.name === key || m.property === key).map((m) => m.content)
}

// Width and height from a PNG's IHDR chunk, or null when the file is not a PNG.
function pngSize(path: string) {
  const b = readFileSync(path)
  if (b.length < 24 || b.toString('ascii', 1, 4) !== 'PNG') return null
  return { width: b.readUInt32BE(16), height: b.readUInt32BE(20) }
}

function jsonLd(html: string) {
  return [...html.matchAll(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g)].map((m) => JSON.parse(m[1]!) as Record<string, unknown>)
}

type Node = Record<string, any>

const W3C_DATETIME = /^\d{4}-\d{2}-\d{2}(T\d{2}:\d{2}(:\d{2}(\.\d+)?)?(Z|[+-]\d{2}:\d{2}))?$/
const expectedAlternates = [...LANGS.map((l) => `${l.htmlLang} ${SITE_URL}${l.path}`), `x-default ${SITE_URL}${LANG_INFO.en.path}`].sort()

for (const lang of LANGS) {
  const where = lang.code
  const file = join(lang.path, 'index.html')
  if (!existsSync(join(dist, file))) {
    failures.push(`${where}: ${file} is missing`)
    continue
  }
  const html = read(file)
  const t = DICTS[lang.code]
  const url = SITE_URL + lang.path
  const image = SITE_URL + ogImagePath(lang.code)
  const body = decode(html.replace(/<script[\s\S]*?<\/script>/g, '').replace(/<[^>]+>/g, ' ')).replace(/\s+/g, ' ')

  // Head tags.
  check(new RegExp(`<html[^>]* lang="${lang.htmlLang}"`).test(html), `${where}: <html lang> is not ${lang.htmlLang}`)
  const description = meta(html, 'description')
  check(description.length === 1 && description[0] === t.meta.description, `${where}: description tag does not match the dictionary`)
  check([...t.meta.description].length <= DESCRIPTION_MAX, `${where}: description is ${[...t.meta.description].length} characters, over ${DESCRIPTION_MAX}`)
  check(meta(html, 'robots')[0] === ROBOTS_INDEX, `${where}: robots is not "${ROBOTS_INDEX}"`)
  const links = tags(html, 'link')
  check(links.filter((l) => l.rel === 'canonical').map((l) => l.href).join() === url, `${where}: canonical is not ${url}`)
  const alternates = links.filter((l) => l.rel === 'alternate' && l.hreflang).map((l) => `${l.hreflang} ${l.href}`).sort()
  check(JSON.stringify(alternates) === JSON.stringify(expectedAlternates), `${where}: hreflang alternates are not every language plus x-default`)
  check(links.some((l) => l.rel === 'manifest' && l.href === '/site.webmanifest'), `${where}: no manifest link`)
  const og: Record<string, string | undefined> = {
    'og:url': url,
    'og:locale': lang.ogLocale,
    'og:title': t.meta.title,
    'og:description': t.meta.description,
    'og:image': image,
    'og:image:secure_url': image,
    'og:image:type': OG_IMAGE.type,
    'og:image:width': String(OG_IMAGE.width),
    'og:image:height': String(OG_IMAGE.height),
    'og:image:alt': t.meta.ogImageAlt,
    'twitter:card': 'summary_large_image',
    'twitter:image': image,
    'twitter:image:alt': t.meta.ogImageAlt,
  }
  for (const [key, value] of Object.entries(og)) check(meta(html, key).join('\n') === value, `${where}: ${key} is ${JSON.stringify(meta(html, key))}, expected ${value}`)
  const locales = meta(html, 'og:locale:alternate').sort()
  check(JSON.stringify(locales) === JSON.stringify(LANGS.filter((l) => l.code !== lang.code).map((l) => l.ogLocale).sort()), `${where}: og:locale:alternate does not list the other languages`)
  const png = join(dist, ogImagePath(lang.code))
  const size = existsSync(png) ? pngSize(png) : null
  check(size?.width === OG_IMAGE.width && size?.height === OG_IMAGE.height, `${where}: ${ogImagePath(lang.code)} is ${size ? `${size.width}×${size.height}` : 'missing or not a PNG'}`)

  // Structured data.
  let blocks: Record<string, unknown>[]
  try {
    blocks = jsonLd(html)
  } catch (err) {
    failures.push(`${where}: JSON-LD does not parse: ${err}`)
    continue
  }
  check(blocks.length === 1, `${where}: ${blocks.length} JSON-LD blocks, expected 1`)
  const graph = (blocks[0]?.['@graph'] ?? []) as Node[]
  check(blocks[0]?.['@context'] === 'https://schema.org', `${where}: JSON-LD @context is not https://schema.org`)
  const ids = new Set(graph.map((n) => n['@id']))
  const refs = JSON.stringify(graph).match(/\{"@id":"[^"]+"\}/g) ?? []
  for (const r of refs) check(ids.has(JSON.parse(r)['@id']), `${where}: JSON-LD reference ${r} has no node`)
  const byType = (type: string) => graph.filter((n) => n['@type'] === type)
  for (const type of ['SoftwareApplication', 'FAQPage', 'WebSite', 'Organization']) check(byType(type).length === 1, `${where}: ${byType(type).length} ${type} nodes, expected 1`)

  const app = byType('SoftwareApplication')[0] ?? {}
  // Google: name and offers.price are required; applicationCategory and operatingSystem are recommended.
  check(app.name === 'Reel', `${where}: SoftwareApplication.name is not Reel`)
  check(app.offers?.['@type'] === 'Offer' && app.offers?.price === '0' && app.offers?.priceCurrency === 'USD', `${where}: SoftwareApplication.offers is not a free Offer with price and priceCurrency`)
  check(app.applicationCategory === 'MultimediaApplication', `${where}: SoftwareApplication.applicationCategory is not MultimediaApplication`)
  check(typeof app.operatingSystem === 'string' && /macOS/.test(app.operatingSystem) && /Windows/.test(app.operatingSystem) && /Linux/.test(app.operatingSystem), `${where}: SoftwareApplication.operatingSystem does not name macOS, Windows and Linux`)
  check(app.description === t.meta.description, `${where}: SoftwareApplication.description is not the page's description`)
  check(app.url === url, `${where}: SoftwareApplication.url is not ${url}`)
  check(app.license === 'https://www.apache.org/licenses/LICENSE-2.0', `${where}: SoftwareApplication.license is not Apache-2.0`)
  check(app.image === image, `${where}: SoftwareApplication.image is not the page's preview image`)
  for (const s of (app.screenshot ?? []) as string[]) check(s.startsWith(SITE_URL) && existsSync(join(dist, s.slice(SITE_URL.length))), `${where}: screenshot ${s} is not in the build`)
  check(Array.isArray(app.screenshot) && app.screenshot.length > 0, `${where}: SoftwareApplication has no screenshot`)
  const downloads = ([] as string[]).concat(app.downloadUrl ?? [])
  check(downloads.length > 0 && downloads.every((d) => d.startsWith('https://github.com/nsgo-dev/reel-app/releases/')), `${where}: SoftwareApplication.downloadUrl is not on the repository's releases`)
  if (app.softwareVersion !== undefined) check(/^\d+\.\d+\.\d+/.test(app.softwareVersion) && downloads.every((d) => d.includes(`/v${app.softwareVersion}/`)), `${where}: softwareVersion ${app.softwareVersion} does not match its downloads`)
  if (process.env.REQUIRE_RELEASE) check(app.softwareVersion, `${where}: SoftwareApplication has no softwareVersion`)
  check(app.author?.['@id'] && app.publisher?.['@id'], `${where}: SoftwareApplication has no author and publisher`)
  if (lang.code === 'en' && !app.aggregateRating && !app.review) notes.push('SoftwareApplication has no aggregateRating or review, which Google requires for the software app rich result; Reel has no ratings to state, so the markup is valid schema.org but not eligible for that result.')

  const faq = byType('FAQPage')[0] ?? {}
  const questions = (faq.mainEntity ?? []) as Node[]
  check(questions.length === t.faq.items.length, `${where}: FAQPage has ${questions.length} questions, the page ${t.faq.items.length}`)
  t.faq.items.forEach(([q, a], i) => {
    const node = questions[i]
    check(node?.['@type'] === 'Question' && node.name === q && node.acceptedAnswer?.['@type'] === 'Answer' && node.acceptedAnswer.text === a, `${where}: FAQ ${i + 1} does not match the page's question and answer`)
    const visible = (s: string) => body.includes(s.replace(/\s+/g, ' '))
    check(visible(q) && visible(a), `${where}: FAQ ${i + 1} is not visible on the page`)
  })
  check(faq.inLanguage === lang.htmlLang, `${where}: FAQPage.inLanguage is not ${lang.htmlLang}`)

  const site = byType('WebSite')[0] ?? {}
  check(site.name === 'Reel' && site.url === SITE_URL + LANG_INFO.en.path, `${where}: WebSite needs name Reel and the site's URL`)

  const org = byType('Organization')[0] ?? {}
  check(org.name && org.url && org.logo?.url, `${where}: Organization needs name, url and logo`)
  check(Array.isArray(org.sameAs) && org.sameAs.includes('https://github.com/nsgo-dev'), `${where}: Organization.sameAs does not list GitHub`)
}

// The 404 page.
const notFound = read('404.html')
check(meta(notFound, 'robots')[0] === 'noindex', '404.html: robots is not noindex')
check(jsonLd(notFound).length === 0, '404.html: has structured data')

// robots.txt and sitemap.xml.
check(read('robots.txt').includes(`Sitemap: ${SITE_URL}/sitemap.xml`), 'robots.txt: no Sitemap line')
check(!/^Disallow: \/$/m.test(read('robots.txt')), 'robots.txt: disallows the whole site')
const sitemap = read('sitemap.xml')
check(sitemap.startsWith('<?xml version="1.0" encoding="UTF-8"?>'), 'sitemap.xml: no XML declaration')
check(sitemap.includes('xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"') && sitemap.includes('xmlns:xhtml="http://www.w3.org/1999/xhtml"'), 'sitemap.xml: namespaces missing')
const expectedPrivacyAlternates = [...LANGS.map((l) => `${l.htmlLang} ${SITE_URL}${privacyPath(l.code)}`), `x-default ${SITE_URL}${privacyPath('en')}`].sort()
const entries = [...sitemap.matchAll(/<url>([\s\S]*?)<\/url>/g)].map((m) => m[1]!)
const locs = entries.map((e) => e.match(/<loc>([^<]+)<\/loc>/)?.[1])
check(JSON.stringify(locs) === JSON.stringify(SITEMAP_PAGES.flatMap((path) => LANGS.map((l) => SITE_URL + path(l.code)))), 'sitemap.xml: <loc> entries are not exactly the language pages and their privacy policies')
check(!sitemap.includes('404'), 'sitemap.xml: lists the 404 page')
for (const e of entries) {
  const lastmod = e.match(/<lastmod>([^<]+)<\/lastmod>/)?.[1] ?? ''
  check(W3C_DATETIME.test(lastmod), `sitemap.xml: lastmod ${lastmod} is not a W3C datetime`)
  const alts = [...e.matchAll(/<xhtml:link rel="alternate" hreflang="([^"]+)" href="([^"]+)"\/>/g)].map((m) => `${m[1]} ${m[2]}`).sort()
  const isPrivacy = e.includes('/privacy/</loc>')
  check(JSON.stringify(alts) === JSON.stringify(isPrivacy ? expectedPrivacyAlternates : expectedAlternates), 'sitemap.xml: an entry lacks the hreflang alternates')
}

// The privacy policies, one per language: indexable, in their language, with their canonical address and every language's policy as an alternate, and the policy's words on the page.
for (const lang of LANGS) {
  const file = join(privacyPath(lang.code), 'index.html')
  const where = file
  if (!existsSync(join(dist, file))) {
    failures.push(`${where}: missing`)
    continue
  }
  const html = read(file)
  const t = DICTS[lang.code].privacy
  check(new RegExp(`<html[^>]* lang="${lang.htmlLang}"`).test(html), `${where}: <html lang> is not ${lang.htmlLang}`)
  check(meta(html, 'robots')[0] === ROBOTS_INDEX, `${where}: robots is not "${ROBOTS_INDEX}"`)
  check(meta(html, 'description')[0] === t.description, `${where}: description is not the policy's`)
  const links = tags(html, 'link')
  check(links.filter((l) => l.rel === 'canonical').map((l) => l.href).join() === SITE_URL + privacyPath(lang.code), `${where}: canonical is not ${SITE_URL + privacyPath(lang.code)}`)
  const alts = links.filter((l) => l.rel === 'alternate').map((l) => `${l.hreflang} ${l.href}`).sort()
  check(JSON.stringify(alts) === JSON.stringify(expectedPrivacyAlternates), `${where}: hreflang alternates are not every language's policy`)
  const body = decode(html.replace(/<script[\s\S]*?<\/script>/g, '').replace(/<[^>]+>/g, ' ')).replace(/\s+/g, ' ')
  for (const [heading, text] of t.sections) check(body.includes(heading) && body.includes(text), `${where}: the section "${heading}" is not on the page`)
}

// The web app manifest.
const manifest = JSON.parse(read('site.webmanifest')) as { name?: string; start_url?: string; theme_color?: string; background_color?: string; icons?: { src: string; sizes: string; type: string; purpose?: string }[] }
const bg = readFileSync(join(root, 'src/styles.css'), 'utf8').match(/--color-bg:\s*(#[0-9a-f]+)/i)?.[1]?.toLowerCase()
check(manifest.name === 'Reel' && manifest.start_url === '/', 'site.webmanifest: needs name and start_url')
check(manifest.theme_color?.toLowerCase() === bg && manifest.background_color?.toLowerCase() === bg, `site.webmanifest: theme and background colours are not --color-bg (${bg})`)
const themeMeta = meta(read('index.html'), 'theme-color')[0]?.toLowerCase()
check(themeMeta === bg, `theme-color meta ${themeMeta} is not --color-bg (${bg})`)
for (const icon of manifest.icons ?? []) {
  const path = join(dist, icon.src)
  if (!existsSync(path)) {
    failures.push(`site.webmanifest: ${icon.src} is missing`)
    continue
  }
  if (icon.type !== 'image/png') continue
  const s = pngSize(path)
  check(s && `${s.width}x${s.height}` === icon.sizes, `site.webmanifest: ${icon.src} is not ${icon.sizes}`)
}
for (const need of ['192x192 any', '512x512 any', '192x192 maskable', '512x512 maskable']) check(manifest.icons?.some((i) => `${i.sizes} ${i.purpose ?? 'any'}` === need), `site.webmanifest: no ${need} icon`)

for (const n of notes) console.log(`note: ${n}`)
if (failures.length) {
  for (const f of failures) console.error(`fail: ${f}`)
  console.error(`${failures.length} SEO check(s) failed`)
  process.exit(1)
}
console.log(`SEO checks passed: ${LANGS.length} language pages, ${LANGS.length} privacy policies, 404.html, robots.txt, sitemap.xml, site.webmanifest`)
