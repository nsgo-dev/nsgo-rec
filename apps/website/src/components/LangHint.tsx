import { useEffect, useId, useState } from 'react'
import { DICTS, LANG_INFO, preferredLang, type Lang } from '../i18n'
import { CloseIcon } from './icons'
import { LangLink, readLangChoice, saveLangChoice } from './LangMenu'

// Offers, in its own language, the page in the visitor's browser language when that differs from the page's. Nothing is rendered on the server or for visitors who already picked a language, so crawlers and links always get the page they asked for.
export function LangHint({ lang }: { lang: Lang }) {
  const [offer, setOffer] = useState<Lang | null>(null)
  const textId = useId()

  useEffect(() => {
    if (readLangChoice()) return
    const preferred = preferredLang(navigator.languages.length ? navigator.languages : [navigator.language])
    setOffer(preferred && preferred !== lang ? preferred : null)
  }, [lang])

  if (!offer) return null
  const h = DICTS[offer].langHint
  const htmlLang = LANG_INFO[offer].htmlLang
  return (
    <aside
      lang={htmlLang}
      aria-labelledby={textId}
      className="fixed inset-x-4 bottom-4 z-30 flex items-center gap-3 rounded-2xl border border-black/7 bg-white py-2.5 pr-2.5 pl-4 text-sm text-ink shadow-lift sm:right-6 sm:left-auto sm:max-w-[26rem]"
      style={{ animation: 'up .5s both' }}
    >
      <span id={textId} className="flex-1 leading-snug">
        {h.text}
      </span>
      <LangLink lang={offer} onClick={() => saveLangChoice(offer)} className="btn flex h-9 shrink-0 items-center rounded-[18px] bg-accent px-4 font-bold whitespace-nowrap text-white no-underline">
        {h.switch}
      </LangLink>
      <button
        type="button"
        aria-label={h.dismiss}
        onClick={() => {
          saveLangChoice(lang)
          setOffer(null)
        }}
        className="flex h-9 w-9 shrink-0 cursor-pointer items-center justify-center rounded-full border-0 bg-transparent text-muted hover:bg-soft"
      >
        <CloseIcon />
      </button>
    </aside>
  )
}
