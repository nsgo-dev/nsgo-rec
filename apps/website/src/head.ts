import { DICTS, LANGS, LANG_INFO, SITE_URL, type Lang } from './i18n'

// Per-route head tags: title, description, canonical, hreflang alternates for every language plus x-default (the English root), Open Graph and Twitter cards. The og:locale:alternate tags are rendered by the root document, since HeadContent keeps only one meta tag per property.
export function pageHead(lang: Lang) {
  const t = DICTS[lang].meta
  const url = SITE_URL + LANG_INFO[lang].path
  const image = `${SITE_URL}/og.png`
  return {
    meta: [
      { title: t.title },
      { name: 'description', content: t.description },
      { property: 'og:type', content: 'website' },
      { property: 'og:site_name', content: 'Reel' },
      { property: 'og:title', content: t.title },
      { property: 'og:description', content: t.description },
      { property: 'og:url', content: url },
      { property: 'og:locale', content: LANG_INFO[lang].ogLocale },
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
      ...LANGS.map((l) => ({ rel: 'alternate', hrefLang: l.htmlLang, href: SITE_URL + l.path })),
      { rel: 'alternate', hrefLang: 'x-default', href: SITE_URL + LANG_INFO.en.path },
    ],
  }
}

// Unknown paths: the 404 page, kept out of search results.
export const notFoundHead = { meta: [{ title: 'Page not found · Reel' }, { name: 'robots', content: 'noindex' }] }
