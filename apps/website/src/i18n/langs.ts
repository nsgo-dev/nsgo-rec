// Every language the website ships, in menu order. `path` is where its page is prerendered; English stays at the root so existing links and crawlers keep landing on it. `name` is the language's own name (an endonym), shown in the language menu.
export const LANGS = [
  { code: 'en', path: '/', htmlLang: 'en', ogLocale: 'en_US', name: 'English' },
  { code: 'zh', path: '/zh/', htmlLang: 'zh-CN', ogLocale: 'zh_CN', name: '简体中文' },
  { code: 'zh-hant', path: '/zh-hant/', htmlLang: 'zh-Hant', ogLocale: 'zh_TW', name: '繁體中文' },
  { code: 'ja', path: '/ja/', htmlLang: 'ja', ogLocale: 'ja_JP', name: '日本語' },
  { code: 'ko', path: '/ko/', htmlLang: 'ko', ogLocale: 'ko_KR', name: '한국어' },
  { code: 'es', path: '/es/', htmlLang: 'es', ogLocale: 'es_ES', name: 'Español' },
  { code: 'pt-br', path: '/pt-br/', htmlLang: 'pt-BR', ogLocale: 'pt_BR', name: 'Português (Brasil)' },
  { code: 'fr', path: '/fr/', htmlLang: 'fr', ogLocale: 'fr_FR', name: 'Français' },
  { code: 'de', path: '/de/', htmlLang: 'de', ogLocale: 'de_DE', name: 'Deutsch' },
  { code: 'ru', path: '/ru/', htmlLang: 'ru', ogLocale: 'ru_RU', name: 'Русский' },
  { code: 'it', path: '/it/', htmlLang: 'it', ogLocale: 'it_IT', name: 'Italiano' },
  { code: 'tr', path: '/tr/', htmlLang: 'tr', ogLocale: 'tr_TR', name: 'Türkçe' },
  { code: 'id', path: '/id/', htmlLang: 'id', ogLocale: 'id_ID', name: 'Bahasa Indonesia' },
  { code: 'vi', path: '/vi/', htmlLang: 'vi', ogLocale: 'vi_VN', name: 'Tiếng Việt' },
  { code: 'th', path: '/th/', htmlLang: 'th', ogLocale: 'th_TH', name: 'ไทย' },
  { code: 'pl', path: '/pl/', htmlLang: 'pl', ogLocale: 'pl_PL', name: 'Polski' },
] as const

export type Lang = (typeof LANGS)[number]['code']
export type LangInfo = (typeof LANGS)[number]

export const LANG_INFO = Object.fromEntries(LANGS.map((l) => [l.code, l])) as { [K in Lang]: Extract<LangInfo, { code: K }> }

export function isLang(value: string): value is Lang {
  return Object.hasOwn(LANG_INFO, value)
}

// The language a path belongs to: its first segment when that is a language code, English otherwise.
export function langFromPath(pathname: string): Lang {
  const first = pathname.split('/')[1] ?? ''
  return first !== 'en' && isLang(first) ? first : 'en'
}

// The supported language that best matches the browser's preferences, or null when none does. Chinese is split by script: explicit Hans tags get Simplified, explicit Hant tags and Taiwan, Hong Kong and Macau get Traditional; every other Chinese tag gets Simplified. Any Portuguese gets the Brazilian page, the only Portuguese one.
export function preferredLang(browserLangs: readonly string[]): Lang | null {
  for (const tag of browserLangs) {
    const lower = tag.toLowerCase()
    const [primary = ''] = lower.split('-')
    if (primary === 'zh') return !/-hans(-|$)/.test(lower) && /-(hant|tw|hk|mo)(-|$)/.test(lower) ? 'zh-hant' : 'zh'
    if (primary === 'pt') return 'pt-br'
    if (isLang(primary)) return primary
  }
  return null
}

// Whether a /$lang/ segment names a language page; English is the root, so /en/ is not one.
export function isPageLang(value: string): value is Exclude<Lang, 'en'> {
  return value !== 'en' && isLang(value)
}
