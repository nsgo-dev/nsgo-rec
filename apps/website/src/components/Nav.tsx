import type { Dict, Lang } from '../i18n'
import { LangLink, LangMenu } from './LangMenu'
import { Mark } from './Mark'

export function Nav({ t, lang }: { t: Dict; lang: Lang }) {
  const links = [
    ['#features', t.nav.features],
    ['#how', t.nav.how],
    ['#download', t.nav.download],
    ['#faq', t.nav.faq],
  ] as const
  return (
    <header className="sticky top-0 z-20 border-b border-line bg-white/92 backdrop-blur-md">
      <nav aria-label={t.nav.aria} className="mx-auto flex h-[72px] max-w-[1248px] items-center gap-4 px-4 sm:gap-9 sm:px-6">
        <LangLink lang={lang} aria-label={t.nav.home} className="flex items-center gap-2.5 text-xl font-extrabold text-ink no-underline">
          <Mark />
          Reel
        </LangLink>
        <div className="hidden gap-7 text-[15px] font-semibold min-[860px]:flex">
          {links.map(([href, label]) => (
            <a key={href} href={href} className="nl text-ink no-underline">
              {label}
            </a>
          ))}
        </div>
        <div className="flex-1" />
        <LangMenu t={t} lang={lang} />
        <a href="#download" className="btn flex h-[42px] items-center rounded-[21px] bg-accent px-5 text-[15px] font-bold whitespace-nowrap text-white no-underline shadow-[0_8px_20px_var(--color-glow)]">
          {t.nav.cta}
        </a>
      </nav>
    </header>
  )
}
