import { useState, type KeyboardEvent } from 'react'
import { CHROME_STORE_URL, RELEASES_URL, REPO_URL, privacyPath, type Dict, type Lang } from '../i18n'
import { PLATFORMS, useVisitorPlatform, type Platform } from '../platform'
import { BUILD_RELEASE } from '../build-info'
import { useLatestRelease } from '../release'
import { BrowserIcon, DownloadIcon, GitHubIcon } from './icons'
import { SectionHead } from './SectionHead'
import { clock, useTicker } from './useTicker'

function ScreenContent({ time }: { time: string }) {
  return (
    <div className="relative flex h-full w-full overflow-hidden rounded-[7px] bg-white">
      <div className="box-border flex w-[22%] flex-col gap-[5px] border-r border-mock-line bg-[#FBFBFC] px-1.5 py-2">
        <span className="h-[5px] w-[70%] rounded-[3px] bg-mock-ink" />
        <span className="mt-1 h-1 rounded-sm bg-[#E5E7EB]" />
        <span className="h-1 w-[80%] rounded-sm bg-[#E5E7EB]" />
        <span className="h-1 w-[60%] rounded-sm bg-[#E5E7EB]" />
      </div>
      <div className="flex flex-1 flex-col gap-[5px] p-2">
        <div className="flex gap-1">
          <span className="h-4 flex-1 rounded-[3px] border border-mock-line" />
          <span className="h-4 flex-1 rounded-[3px] border border-mock-line" />
          <span className="h-4 flex-1 rounded-[3px] border border-mock-line" />
        </div>
        <svg viewBox="0 0 120 40" preserveAspectRatio="none" className="w-full flex-1">
          <path d="M0 34 C 20 30, 30 20, 50 22 S 80 6, 96 8 S 114 14, 120 12" fill="none" stroke="#0B5E73" strokeWidth="2" />
        </svg>
      </div>
      <div className="absolute top-1.5 right-1.5 bottom-1.5 left-[24%] rounded-[2px] border border-dashed border-rec-soft" />
      <div className="absolute bottom-1.5 left-1/2 flex h-4 -translate-x-1/2 items-center gap-[3px] rounded-lg bg-white px-1 shadow-[0_3px_8px_rgba(0,0,0,0.2)]">
        <span className="ml-0.5 h-1 w-1 rounded-full bg-rec" style={{ animation: 'pulse 1.2s infinite' }} />
        <span className="font-mono text-[7px] font-semibold text-mock-ink">{time}</span>
        <span className="h-2.5 w-2.5 rounded-[5px] bg-rec" />
        <span className="h-2.5 w-2.5 rounded-[5px] bg-soft" />
      </div>
    </div>
  )
}

function MacArt({ time }: { time: string }) {
  return (
    <div className="flex flex-col items-center" style={{ animation: 'floatsm 4s ease-in-out infinite' }}>
      <div className="box-border h-[140px] w-[220px] rounded-t-[14px] bg-[#1F2937] p-[7px]">
        <ScreenContent time={time} />
      </div>
      <div className="h-3 w-[268px] rounded-b-[14px] bg-[linear-gradient(180deg,#E5E7EB,#C9CDD3)]" />
    </div>
  )
}

function DesktopArt({ time }: { time: string }) {
  return (
    <div className="flex flex-col items-center" style={{ animation: 'floatsm 4s ease-in-out infinite' }}>
      <div className="box-border flex h-[142px] w-[236px] flex-col rounded-[10px] bg-[#1F2937] p-1.5">
        <div className="min-h-0 flex-1">
          <ScreenContent time={time} />
        </div>
        <div className="mt-[3px] h-3 rounded-[3px] bg-[#E5E7EB]" />
      </div>
      <div className="h-4 w-[18px] bg-[linear-gradient(180deg,#9CA3AF,#6B7280)]" />
      <div className="h-2 w-[100px] rounded-[5px] bg-[#6B7280]" />
    </div>
  )
}

const primaryClass = 'btn flex h-[54px] items-center gap-2.5 rounded-[27px] bg-accent px-[26px] text-base font-bold text-white no-underline shadow-glow'
const secondaryClass = 'btn flex h-[54px] items-center gap-2 rounded-[27px] border border-black/10 bg-white px-[22px] text-[15px] font-semibold text-ink no-underline'
const smallClass = 'btn flex h-10 items-center gap-2 rounded-[20px] border border-black/10 bg-white px-4 text-sm font-semibold text-ink no-underline'

// The platform's download: its installer from the latest release, else the release's page or GitHub Releases while there is none or it is loading.
function PlatformPanel({ t, plat }: { t: Dict; plat: Platform }) {
  const { data } = useLatestRelease()
  const d = t.download
  const asset = data ? { mac: data.assets.mac, windows: data.assets.windows, linux: data.assets.deb }[plat] : null
  const others = plat === 'linux' && data ? ([[d.linux.appImage, data.assets.appImage], [d.linux.arch, data.assets.arch]] as const) : []
  return (
    <>
      <div className="flex flex-wrap justify-center gap-3">
        {asset && data ? (
          <a href={asset.url} className={primaryClass}>
            <DownloadIcon />
            {plat === 'linux' ? d.linux.deb : d.ctaVersion.replace('{version}', data.version)}
          </a>
        ) : (
          <a href={data?.pageUrl ?? RELEASES_URL} className={primaryClass}>
            <DownloadIcon />
            {data ? d.ctaVersion.replace('{version}', data.version) : d.releases}
          </a>
        )}
        <a href={`${REPO_URL}#build-and-run`} className={secondaryClass}>
          <GitHubIcon />
          {d.source}
        </a>
      </div>
      {others.some(([, a]) => a) && (
        <div className="flex flex-wrap justify-center gap-2">
          {others.map(([label, a]) =>
            a ? (
              <a key={label} href={a.url} className={smallClass}>
                <DownloadIcon size={14} />
                {label}
              </a>
            ) : null,
          )}
        </div>
      )}
      {data === null && <p className="m-0 max-w-[34em] text-sm text-muted">{d.noRelease}</p>}
      {plat === 'linux' && <p className="m-0 max-w-[34em] text-sm text-balance text-muted">{d.linux.note}</p>}
      <div className="text-[13px] font-semibold text-balance text-muted">{d[plat].meta}</div>
    </>
  )
}

// Reel for Chrome: a button to its Chrome Web Store listing once it is live; until then the zip of the latest release, or "coming soon" while that release has none. The release the site was built with stands in while the browser's query loads, as the website is rebuilt for every release. Its privacy policy either way, which the listing links to.
function ChromeCard({ t, lang }: { t: Dict; lang: Lang }) {
  const c = t.chrome
  const { data } = useLatestRelease()
  const zip = (data === undefined ? BUILD_RELEASE : data)?.chromeZip ?? null
  return (
    <div data-testid="chrome-card" className="reveal r3 box-border flex w-full max-w-[640px] flex-wrap items-center gap-x-5 gap-y-4 rounded-[24px] border border-white/95 bg-white/75 px-6 py-5 text-left backdrop-blur-xl" style={{ boxShadow: '0 18px 50px var(--color-glow-soft)' }}>
      <span aria-hidden="true" className="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl bg-soft text-accent">
        <BrowserIcon size={24} />
      </span>
      <div className="flex min-w-[min(220px,100%)] flex-1 flex-col gap-1">
        <h3 className="m-0 text-lg font-extrabold">{c.title}</h3>
        <p className="m-0 text-sm leading-[1.6] text-muted">{c.body}</p>
        <a href={privacyPath(lang)} className="nl self-start text-[13px] font-semibold text-accent no-underline">
          {c.privacy}
        </a>
      </div>
      {CHROME_STORE_URL ? (
        <a href={CHROME_STORE_URL} className={smallClass}>
          <DownloadIcon size={14} />
          {c.add}
        </a>
      ) : zip ? (
        <a href={zip.url} className={smallClass}>
          <DownloadIcon size={14} />
          {c.zip}
        </a>
      ) : (
        <span className="rounded-[14px] bg-soft px-3 py-1.5 text-[13px] font-bold text-accent">{c.soon}</span>
      )}
    </div>
  )
}

export function Download({ t, lang }: { t: Dict; lang: Lang }) {
  // The visitor's own platform is open until they choose another.
  const visitor = useVisitorPlatform()
  const [chosen, setPlat] = useState<Platform | null>(null)
  const plat = chosen ?? visitor
  const time = clock(useTicker())
  const title = t.download[plat].title

  // Arrow keys move between tabs, as the WAI-ARIA tabs pattern expects.
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
    const i = PLATFORMS.indexOf(plat)
    const next = PLATFORMS[(i + (e.key === 'ArrowRight' ? 1 : PLATFORMS.length - 1)) % PLATFORMS.length] ?? 'mac'
    setPlat(next)
    document.getElementById(`tab-${next}`)?.focus()
  }

  return (
    <section id="download" className="relative overflow-hidden">
      <div aria-hidden="true" className="absolute top-[10%] left-[10%] h-[520px] w-[520px] rounded-full bg-b1 opacity-45 blur-[110px]" />
      <div aria-hidden="true" className="absolute right-[8%] bottom-0 h-[480px] w-[480px] rounded-full bg-b3 opacity-45 blur-[110px]" />
      <div className="relative mx-auto flex max-w-[1248px] flex-col items-center gap-8 px-4 py-24 text-center sm:px-6">
        <SectionHead eyebrow={t.download.eyebrow} title={t.download.title} />
        <div role="tablist" aria-label={t.download.tabsAria} onKeyDown={onKey} className="reveal flex flex-wrap justify-center gap-1 rounded-[26px] border border-line bg-white/80 p-[5px] backdrop-blur-md">
          {PLATFORMS.map((p) => {
            const on = p === plat
            return (
              <button
                key={p}
                id={`tab-${p}`}
                type="button"
                role="tab"
                aria-selected={on}
                aria-controls="download-panel"
                tabIndex={on ? 0 : -1}
                onClick={() => setPlat(p)}
                className={`flex h-11 cursor-pointer items-center gap-2 rounded-[22px] border-0 px-[22px] text-[15px] font-bold transition-[background,color,box-shadow] duration-250 ${on ? 'bg-accent text-white shadow-[0_6px_16px_var(--color-glow)]' : 'bg-transparent text-ink'}`}
              >
                {t.download[p].tab}
              </button>
            )
          })}
        </div>
        <div
          id="download-panel"
          role="tabpanel"
          aria-labelledby={`tab-${plat}`}
          className="reveal r2 box-border w-full max-w-[640px] rounded-panel border border-white/95 bg-white/75 px-5 py-9 backdrop-blur-xl sm:px-8"
          style={{ boxShadow: '0 30px 80px var(--color-glow-soft)' }}
        >
          <div key={plat} className="flex flex-col items-center gap-5" style={{ animation: 'swap .45s var(--ease-soft) both' }}>
            <div aria-hidden="true" className="flex h-40 items-center justify-center">
              {plat === 'mac' ? <MacArt time={time} /> : <DesktopArt time={time} />}
            </div>
            <div className="text-2xl font-extrabold">{title}</div>
            <PlatformPanel t={t} plat={plat} />
          </div>
        </div>
        <ChromeCard t={t} lang={lang} />
      </div>
    </section>
  )
}
