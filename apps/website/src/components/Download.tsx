import { useState, type KeyboardEvent } from 'react'
import { RELEASES_URL, REPO_URL, type Dict } from '../i18n'
import { useLatestRelease } from '../release'
import { DownloadIcon, GitHubIcon } from './icons'
import { SectionHead } from './SectionHead'
import { clock, useTicker } from './useTicker'

type Platform = 'mac' | 'windows' | 'linux'
const PLATFORMS: readonly Platform[] = ['mac', 'windows', 'linux']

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
    <div className="flex flex-col items-center opacity-60 grayscale-[0.4]" style={{ animation: 'floatsm 4s ease-in-out infinite' }}>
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

function MacPanel({ t }: { t: Dict }) {
  const { data } = useLatestRelease()
  const d = t.download.mac
  const primaryClass = 'btn flex h-[54px] items-center gap-2.5 rounded-[27px] bg-accent px-[26px] text-base font-bold text-white no-underline shadow-glow'
  const secondaryClass = 'btn flex h-[54px] items-center gap-2 rounded-[27px] border border-black/10 bg-white px-[22px] text-[15px] font-semibold text-ink no-underline'
  return (
    <>
      <div className="flex flex-wrap justify-center gap-3">
        {data?.macAsset ? (
          <a href={data.macAsset.url} className={primaryClass}>
            <DownloadIcon />
            {d.ctaVersion.replace('{version}', data.version)}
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
      {data === null && <p className="m-0 max-w-[34em] text-sm text-muted">{d.noRelease}</p>}
      <div className="text-[13px] font-semibold text-muted">{d.meta}</div>
    </>
  )
}

export function Download({ t }: { t: Dict }) {
  const [plat, setPlat] = useState<Platform>('mac')
  const time = clock(useTicker())
  const label: Record<Platform, string> = { mac: t.download.mac.tab, windows: t.download.soon.windows, linux: t.download.soon.linux }
  const title = plat === 'mac' ? t.download.mac.title : t.download.soon.title.replace('{platform}', label[plat])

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
                {label[p]}
                {p !== 'mac' && <span className={`rounded-md px-1.5 text-[11px] ${on ? 'bg-white/20' : 'bg-soft text-accent'}`}>{t.download.soon.badge}</span>}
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
            {plat === 'mac' ? (
              <MacPanel t={t} />
            ) : (
              <>
                <a href={REPO_URL} className="btn flex h-[54px] items-center gap-2.5 rounded-[27px] border border-black/10 bg-white px-[26px] text-base font-bold text-ink no-underline">
                  <GitHubIcon />
                  {t.download.soon.cta}
                </a>
                <div className="max-w-[34em] text-[13px] font-semibold text-muted">{t.download.soon.meta}</div>
              </>
            )}
          </div>
        </div>
      </div>
    </section>
  )
}
