import { BUILD_RELEASE } from './build-info'
import { DICTS, LANGS, LANG_INFO, SITE_URL, privacyPath, type Lang } from './i18n'
import { OG_IMAGE, ROBOTS_INDEX, ogImagePath, structuredData } from './seo'

// Per-route head tags: title, description, robots, canonical, hreflang alternates for every language plus x-default (the English root), Open Graph and Twitter cards with the language's own preview image, and the page's JSON-LD (seo.ts). The og:locale:alternate tags are rendered by the root document, since HeadContent keeps only one meta tag per property.
export function pageHead(lang: Lang) {
  const t = DICTS[lang].meta
  const url = SITE_URL + LANG_INFO[lang].path
  const image = SITE_URL + ogImagePath(lang)
  return {
    meta: [
      { title: t.title },
      { name: 'description', content: t.description },
      { name: 'robots', content: ROBOTS_INDEX },
      { property: 'og:type', content: 'website' },
      { property: 'og:site_name', content: 'Reel' },
      { property: 'og:title', content: t.title },
      { property: 'og:description', content: t.description },
      { property: 'og:url', content: url },
      { property: 'og:locale', content: LANG_INFO[lang].ogLocale },
      { property: 'og:image', content: image },
      { property: 'og:image:secure_url', content: image },
      { property: 'og:image:type', content: OG_IMAGE.type },
      { property: 'og:image:width', content: String(OG_IMAGE.width) },
      { property: 'og:image:height', content: String(OG_IMAGE.height) },
      { property: 'og:image:alt', content: t.ogImageAlt },
      { name: 'twitter:card', content: 'summary_large_image' },
      { name: 'twitter:title', content: t.title },
      { name: 'twitter:description', content: t.description },
      { name: 'twitter:image', content: image },
      { name: 'twitter:image:alt', content: t.ogImageAlt },
      { 'script:ld+json': structuredData(lang, BUILD_RELEASE) },
    ],
    links: [
      { rel: 'canonical', href: url },
      ...LANGS.map((l) => ({ rel: 'alternate', hrefLang: l.htmlLang, href: SITE_URL + l.path })),
      { rel: 'alternate', hrefLang: 'x-default', href: SITE_URL + LANG_INFO.en.path },
    ],
  }
}

// The privacy policy's head: its title and description, indexable, with its canonical address and the other languages' policies as hreflang alternates (x-default is the English one). It carries no structured data or preview image of its own.
export function privacyHead(lang: Lang) {
  const t = DICTS[lang].privacy
  const url = SITE_URL + privacyPath(lang)
  return {
    meta: [
      { title: `${t.title} · Reel` },
      { name: 'description', content: t.description },
      { name: 'robots', content: ROBOTS_INDEX },
      { property: 'og:type', content: 'article' },
      { property: 'og:site_name', content: 'Reel' },
      { property: 'og:title', content: t.title },
      { property: 'og:description', content: t.description },
      { property: 'og:url', content: url },
      { property: 'og:locale', content: LANG_INFO[lang].ogLocale },
    ],
    links: [
      { rel: 'canonical', href: url },
      ...LANGS.map((l) => ({ rel: 'alternate', hrefLang: l.htmlLang, href: SITE_URL + privacyPath(l.code) })),
      { rel: 'alternate', hrefLang: 'x-default', href: SITE_URL + privacyPath('en') },
    ],
  }
}

// Unknown paths: the 404 page, kept out of search results and out of sitemap.xml.
export const notFoundHead = { meta: [{ title: 'Page not found · Reel' }, { name: 'robots', content: 'noindex' }] }
