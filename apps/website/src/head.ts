import { DICTS, HTML_LANG, LANG_PATH, OG_LOCALE, SITE_URL, type Lang } from './i18n'

// Per-route head tags: title, description, canonical, hreflang alternates, Open Graph and Twitter cards.
export function pageHead(lang: Lang) {
  const t = DICTS[lang].meta
  const url = SITE_URL + LANG_PATH[lang]
  const image = `${SITE_URL}/og.png`
  const other: Lang = lang === 'en' ? 'zh' : 'en'
  return {
    meta: [
      { title: t.title },
      { name: 'description', content: t.description },
      { property: 'og:type', content: 'website' },
      { property: 'og:site_name', content: 'Reel' },
      { property: 'og:title', content: t.title },
      { property: 'og:description', content: t.description },
      { property: 'og:url', content: url },
      { property: 'og:locale', content: OG_LOCALE[lang] },
      { property: 'og:locale:alternate', content: OG_LOCALE[other] },
      { property: 'og:image', content: image },
      { property: 'og:image:width', content: '1200' },
      { property: 'og:image:height', content: '630' },
      { property: 'og:image:alt', content: t.ogImageAlt },
      { name: 'twitter:card', content: 'summary_large_image' },
      { name: 'twitter:title', content: t.title },
      { name: 'twitter:description', content: t.description },
      { name: 'twitter:image', content: image },
      { name: 'twitter:image:alt', content: t.ogImageAlt },
    ],
    links: [
      { rel: 'canonical', href: url },
      { rel: 'alternate', hrefLang: HTML_LANG.en, href: SITE_URL + LANG_PATH.en },
      { rel: 'alternate', hrefLang: HTML_LANG.zh, href: SITE_URL + LANG_PATH.zh },
      { rel: 'alternate', hrefLang: 'x-default', href: SITE_URL + LANG_PATH.en },
    ],
  }
}
