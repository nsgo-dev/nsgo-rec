import { DICTS, PRIVACY_UPDATED, REPO_URL, type Lang } from '../i18n'
import { Footer } from './Footer'
import { LangLink, LangMenu } from './LangMenu'
import { Mark } from './Mark'

// The privacy policy, in every language at /privacy/ and /<lang>/privacy/: what the desktop app, Reel for Chrome and this website keep and send (nothing). The Chrome Web Store listing links to it.
export function Privacy({ lang }: { lang: Lang }) {
  const t = DICTS[lang]
  const p = t.privacy
  return (
    <div className="min-h-screen overflow-x-clip bg-bg text-ink">
      <header className="sticky top-0 z-20 border-b border-line bg-white/92 backdrop-blur-md">
        <nav aria-label={t.nav.aria} className="mx-auto flex h-[72px] max-w-[1248px] items-center gap-4 px-4 sm:px-6">
          <LangLink lang={lang} aria-label={t.nav.home} className="flex items-center gap-2.5 text-xl font-extrabold text-ink no-underline">
            <Mark />
            Reel
          </LangLink>
          <div className="flex-1" />
          <LangMenu t={t} lang={lang} page="privacy" />
        </nav>
      </header>
      <main className="mx-auto flex max-w-[760px] flex-col gap-9 px-4 py-16 sm:px-6">
        <div className="flex flex-col gap-3">
          <h1 className="m-0 text-[clamp(32px,4.2vw,48px)] font-extrabold tracking-[-0.025em]">{p.title}</h1>
          <p className="m-0 text-sm font-semibold text-muted">
            {p.updated}: <time dateTime={PRIVACY_UPDATED}>{PRIVACY_UPDATED}</time>
          </p>
        </div>
        <p className="m-0 text-[17px] leading-[1.8]">{p.intro}</p>
        {p.sections.map(([heading, body]) => (
          <section key={heading} className="flex flex-col gap-2.5">
            <h2 className="m-0 text-xl font-extrabold">{heading}</h2>
            <p className="m-0 text-[15px] leading-[1.8] text-muted">{body}</p>
          </section>
        ))}
        <p className="m-0 text-[15px]">
          {p.contact}{' '}
          <a href={`${REPO_URL}/issues`} className="font-semibold text-accent">
            {p.issues}
          </a>
        </p>
        <LangLink lang={lang} className="btn flex h-12 items-center self-start rounded-3xl bg-accent px-6 font-bold text-white no-underline shadow-glow">
          {p.back}
        </LangLink>
      </main>
      <Footer t={t} lang={lang} page="privacy" />
    </div>
  )
}
