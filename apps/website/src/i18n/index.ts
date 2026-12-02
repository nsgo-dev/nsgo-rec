import { de } from './de'
import type { Dict } from './dict'
import { en } from './en'
import { es } from './es'
import { fr } from './fr'
import { id } from './id'
import { it } from './it'
import { ja } from './ja'
import { ko } from './ko'
import type { Lang } from './langs'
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
export const REPO_URL = 'https://github.com/nsgo-dev/nsgo-reel'
export const RELEASES_URL = `${REPO_URL}/releases`
export const NSGO_URL = 'https://github.com/nsgo-dev/nsgo'
export const ZOOM_ISSUE_URL = `${REPO_URL}/issues/3`

// Every language needs a complete Dict: a missing language or string is a type error.
export const DICTS: Record<Lang, Dict> = { en, zh, 'zh-hant': zhHant, ja, ko, es, 'pt-br': ptBr, fr, de, ru, it, tr, id, vi, th, pl }
