import { de } from './de'
import type { Dict } from './dict'
import { en } from './en'
import { es } from './es'
import { fr } from './fr'
import { id } from './id'
import { it } from './it'
import { ja } from './ja'
import { ko } from './ko'
import { LANG_INFO, type Lang } from './langs'
import { pl } from './pl'
import { ptBr } from './pt-br'
import { ru } from './ru'
import { th } from './th'
import { tr } from './tr'
import { vi } from './vi'
import { zh } from './zh'
import { zhHant } from './zh-hant'

export type { Card, Dict } from './dict'
export { LANGS, LANG_INFO, isLang, isPageLang, langFromPath, preferredLang, type Lang, type LangInfo } from './langs'

export const SITE_URL = 'https://reel.nsgo.dev'
export const REPO_URL = 'https://github.com/nsgo-dev/reel-app'
export const RELEASES_URL = `${REPO_URL}/releases`
export const NSGO_URL = 'https://github.com/nsgo-dev/nsgo'
export const ZOOM_ISSUE_URL = `${REPO_URL}/issues/3`

// Reel for Chrome's Chrome Web Store page, null until the listing is live; until then the download section's Chrome card links to the latest release's zip.
export const CHROME_STORE_URL: string | null = null

// When the privacy policy last changed, as an ISO date; change it with the policy.
export const PRIVACY_UPDATED = '2026-12-02'

// A language's privacy policy: /privacy/ for English, /<lang>/privacy/ for the rest.
export function privacyPath(lang: Lang) {
  return `${LANG_INFO[lang].path}privacy/`
}

// Every language needs a complete Dict: a missing language or string is a type error.
export const DICTS: Record<Lang, Dict> = { en, zh, 'zh-hant': zhHant, ja, ko, es, 'pt-br': ptBr, fr, de, ru, it, tr, id, vi, th, pl }
