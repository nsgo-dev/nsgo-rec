import { Link } from '@tanstack/react-router'
import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { LANGS, LANG_INFO, type Dict, type Lang } from '../i18n'
import { CheckIcon, ChevronIcon, GlobeIcon } from './icons'

const CHOICE_KEY = 'reel-lang'

// The language the visitor picked in the menu or the first-visit hint, or null when they never did. Storage can be unavailable (blocked cookies, some private modes); then the hint simply shows again.
export function readLangChoice(): string | null {
  try {
    return localStorage.getItem(CHOICE_KEY)
  } catch {
    return null
  }
}

export function saveLangChoice(lang: Lang) {
  try {
    localStorage.setItem(CHOICE_KEY, lang)
  } catch {
    // Storage is unavailable; the choice just is not remembered.
  }
}

// The site's pages that exist in every language: the home page and the privacy policy.
export type SitePage = 'home' | 'privacy'

// A link to a language's home page, or its privacy policy; English is the root (/, /privacy/), every other language is /$lang/ (/$lang/privacy/).
export function LangLink({ lang, page = 'home', className, onClick, children, ...rest }: { lang: Lang; page?: SitePage; className?: string; onClick?: () => void; children: ReactNode; 'aria-current'?: 'page'; 'aria-label'?: string }) {
  const props = { className, onClick, hrefLang: LANG_INFO[lang].htmlLang, lang: LANG_INFO[lang].htmlLang, ...rest }
  if (page === 'privacy')
    return lang === 'en' ? (
      <Link to="/privacy/" {...props}>
        {children}
      </Link>
    ) : (
      <Link to="/$lang/privacy/" params={{ lang }} {...props}>
        {children}
      </Link>
    )
  return lang === 'en' ? (
    <Link to="/" {...props}>
      {children}
    </Link>
  ) : (
    <Link to="/$lang/" params={{ lang }} {...props}>
      {children}
    </Link>
  )
}

// Disclosure button with a list of links, one per language. On phones the list is placed against the nearest positioned ancestor (the sticky header, or the footer row) rather than the button, so it stays on screen. Escape closes it and returns focus to the button; arrow keys, Home and End move between the links; clicking outside or tabbing away closes it.
// page is the page the menu's links lead to in each language: the one being read.
export function LangMenu({ t, lang, up = false, page = 'home' }: { t: Dict; lang: Lang; up?: boolean; page?: SitePage }) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const listId = useId()
  const name = LANG_INFO[lang].name

  useEffect(() => {
    if (!open) return
    root.current?.querySelector<HTMLAnchorElement>('a[aria-current="page"]')?.focus()
    const onPointerDown = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', onPointerDown)
    return () => document.removeEventListener('pointerdown', onPointerDown)
  }, [open])

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (!open) return
    if (e.key === 'Escape') {
      e.preventDefault()
      setOpen(false)
      button.current?.focus()
      return
    }
    const items = Array.from(root.current?.querySelectorAll<HTMLAnchorElement>('ul a') ?? [])
    const i = items.indexOf(document.activeElement as HTMLAnchorElement)
    const last = items.length - 1
    const next = { ArrowDown: i < last ? i + 1 : 0, ArrowUp: i > 0 ? i - 1 : last, Home: 0, End: last }[e.key]
    if (next === undefined) return
    e.preventDefault()
    items[next]?.focus()
  }

  return (
    <div
      ref={root}
      data-lang-menu
      className="sm:relative"
      onKeyDown={onKeyDown}
      onBlur={(e) => {
        if (open && !root.current?.contains(e.relatedTarget as Node | null)) setOpen(false)
      }}
    >
      <button
        ref={button}
        type="button"
        aria-expanded={open}
        aria-controls={listId}
        aria-label={`${t.nav.language}: ${name}`}
        onClick={() => setOpen((o) => !o)}
        className="nl flex h-10 cursor-pointer items-center gap-1.5 rounded-[20px] border-0 bg-transparent px-2 text-sm font-semibold text-muted"
      >
        <GlobeIcon />
        <span lang={LANG_INFO[lang].htmlLang} className="hidden whitespace-nowrap sm:inline">
          {name}
        </span>
        <ChevronIcon className={`transition-transform ${open ? 'rotate-180' : ''}`} />
      </button>
      <ul
        id={listId}
        hidden={!open}
        className={`absolute right-0 z-30 m-0 grid w-[min(23rem,calc(100vw-2rem))] list-none grid-cols-2 gap-0.5 rounded-2xl border border-black/7 bg-white p-2 shadow-lift ${up ? 'bottom-full mb-2' : 'top-full mt-2 max-sm:right-4'}`}
      >
        {LANGS.map((l) => (
          <li key={l.code}>
            <LangLink
              lang={l.code}
              page={page}
              aria-current={l.code === lang ? 'page' : undefined}
              onClick={() => {
                saveLangChoice(l.code)
                setOpen(false)
              }}
              className="flex min-h-10 items-center justify-between gap-2 rounded-[10px] px-3 py-1.5 text-sm font-semibold text-ink no-underline hover:bg-soft aria-[current=page]:text-accent"
            >
              {l.name}
              {l.code === lang && <CheckIcon size={11} />}
            </LangLink>
          </li>
        ))}
      </ul>
    </div>
  )
}
