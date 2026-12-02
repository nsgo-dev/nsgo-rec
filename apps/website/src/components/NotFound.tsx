import { useEffect, useState } from 'react'
import { DICTS, LANG_INFO, isLang, langFromPath, preferredLang, type Lang } from '../i18n'
import { LangLink, readLangChoice } from './LangMenu'
import { Mark } from './Mark'

// The visitor's language for the 404 page: the language of the path they tried (/ja/missing), then the one they picked before, then their browser's.
function visitorLang(): Lang {
  const fromPath = langFromPath(window.location.pathname)
  if (fromPath !== 'en') return fromPath
  const choice = readLangChoice()
  if (choice && isLang(choice)) return choice
  return preferredLang(navigator.languages.length ? navigator.languages : [navigator.language]) ?? 'en'
}

// One prerendered 404.html serves every unknown path, so the server renders it in English and the browser adds the visitor's language after hydration.
export function NotFound() {
  const [other, setOther] = useState<Lang | null>(null)
  useEffect(() => {
    const lang = visitorLang()
    setOther(lang === 'en' ? null : lang)
  }, [])
  const en = DICTS.en.notFound
  const local = other ? DICTS[other].notFound : null
  const localLang = other ? LANG_INFO[other].htmlLang : undefined
  return (
    <main className="relative flex min-h-screen flex-col items-center justify-center gap-6 overflow-hidden bg-bg px-6 text-center text-ink">
      <div aria-hidden="true" className="absolute top-[10%] left-[-10%] h-[420px] w-[420px] rounded-full bg-b1 opacity-50 blur-[100px]" />
      <div aria-hidden="true" className="absolute right-[-10%] bottom-[5%] h-[420px] w-[420px] rounded-full bg-b2 opacity-50 blur-[100px]" />
      <Mark size={56} className="relative" />
      <p className="relative m-0 font-mono text-sm font-semibold text-accent">404</p>
      <h1 className="relative m-0 text-[clamp(32px,5vw,56px)] font-extrabold tracking-[-0.025em]">
        {en.title}
        {local && (
          <span className="mt-2 block text-[0.6em] text-muted" lang={localLang}>
            {local.title}
          </span>
        )}
      </h1>
      <p className="relative m-0 text-muted">
        {en.body} {local && <span lang={localLang}>{local.body}</span>}
      </p>
      <div className="relative flex flex-wrap justify-center gap-3">
        <LangLink lang="en" className="btn flex h-12 items-center rounded-3xl bg-accent px-6 font-bold text-white no-underline shadow-glow">
          {en.back}
        </LangLink>
        {other && local && (
          <LangLink lang={other} className="btn flex h-12 items-center rounded-3xl border border-black/10 bg-white px-6 font-bold text-ink no-underline">
            {local.back}
          </LangLink>
        )}
      </div>
    </main>
  )
}
