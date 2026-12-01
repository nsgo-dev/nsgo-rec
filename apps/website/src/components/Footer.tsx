import { Link } from '@tanstack/react-router'
import { NSGO_URL, REPO_URL, type Dict, type Lang } from '../i18n'
import { DownloadIcon } from './icons'
import { Mark } from './Mark'

function Column({ title, links }: { title: string; links: readonly (readonly [string, string])[] }) {
  return (
    <nav aria-label={title} className="flex min-w-[120px] flex-col gap-3 text-sm">
      <span className="font-extrabold text-ink">{title}</span>
      {links.map(([href, label]) => (
        <a key={label} href={href} className="nl text-muted no-underline">
          {label}
        </a>
      ))}
    </nav>
  )
}

export function Footer({ t, lang }: { t: Dict; lang: Lang }) {
  const f = t.footer
  return (
    <footer className="border-t border-black/7 bg-white">
      <div className="mx-auto flex max-w-[1248px] flex-col gap-10 px-4 pt-14 pb-7 sm:px-6">
        <div className="flex flex-wrap gap-x-16 gap-y-10">
          <div className="flex flex-[1_1_260px] flex-col gap-3.5">
            <span className="flex items-center gap-2.5 text-lg font-extrabold text-ink">
              <Mark />
              Reel
            </span>
            <span className="max-w-[22em] text-sm leading-[1.7] text-muted">{f.tagline}</span>
            <a href="#download" className="btn flex h-10 items-center gap-2 self-start rounded-[20px] bg-soft px-4 text-sm font-bold text-accent no-underline">
              <DownloadIcon size={15} />
              {t.nav.cta}
            </a>
          </div>
          <Column
            title={f.product}
            links={[
              ['#features', t.nav.features],
              ['#download', t.nav.download],
              [`${REPO_URL}/blob/main/CHANGELOG.md`, f.changelog],
            ]}
          />
          <Column
            title={f.resources}
            links={[
              ['#how', t.nav.how],
              ['#faq', t.nav.faq],
              [`${REPO_URL}/issues`, f.reportIssue],
            ]}
          />
          <Column
            title={f.openSource}
            links={[
              [REPO_URL, f.source],
              [`${REPO_URL}/blob/main/LICENSE`, f.license],
              [NSGO_URL, f.nsgo],
            ]}
          />
        </div>
        <div className="flex flex-wrap items-center gap-3 border-t border-black/7 pt-6 text-[13px] text-muted">
          <span>{f.copyright}</span>
          <span className="flex-1" />
          <a href={NSGO_URL} className="nl text-muted no-underline">
            {f.builtWith}
          </a>
          <span aria-hidden="true">·</span>
          <Link to={lang === 'zh' ? '/' : '/zh/'} aria-label={t.nav.langName} className="nl text-muted no-underline">
            {t.nav.langLabel}
          </Link>
        </div>
      </div>
    </footer>
  )
}
