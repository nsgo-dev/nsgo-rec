import { useEffect, useRef, useState } from 'react'
import { REPO_URL, type Dict } from '../i18n'
import { CursorIcon, DownloadIcon, GitHubIcon, LaptopIcon, MonitorIcon, TerminalIcon } from './icons'

const FRAMES = [
  { left: '8%', top: '18%', w: 120, h: 72, dur: 24, delay: 0 },
  { left: '78%', top: '30%', w: 160, h: 96, dur: 28, delay: 6 },
  { left: '22%', top: '60%', w: 100, h: 60, dur: 22, delay: 12 },
  { left: '64%', top: '72%', w: 140, h: 84, dur: 26, delay: 3 },
  { left: '44%', top: '12%', w: 90, h: 54, dur: 30, delay: 9 },
] as const

// Four corner brackets, like the selection overlay's handles, drifting up through the hero.
function FloatingFrame({ f }: { f: (typeof FRAMES)[number] }) {
  const corner = 'absolute h-3.5 w-3.5 border-accent'
  return (
    <div
      className="absolute opacity-0 will-change-[transform,opacity]"
      style={{ left: f.left, top: f.top, width: f.w, height: f.h, animation: `frameup ${f.dur}s ${f.delay}s linear infinite` }}
    >
      <span className={`${corner} top-0 left-0 border-t-2 border-l-2`} />
      <span className={`${corner} top-0 right-0 border-t-2 border-r-2`} />
      <span className={`${corner} bottom-0 left-0 border-b-2 border-l-2`} />
      <span className={`${corner} right-0 bottom-0 border-r-2 border-b-2`} />
    </div>
  )
}

function HeroBackground({ paused }: { paused: boolean }) {
  return (
    <div aria-hidden="true" className={`pointer-events-none absolute inset-0 overflow-hidden [contain:strict] ${paused ? 'bg-paused' : ''}`}>
      <div className="absolute top-[6%] left-[-18%] aspect-square w-[62%] rounded-full opacity-85 will-change-transform" style={{ background: 'radial-gradient(closest-side, var(--color-b1), rgba(255,255,255,0))', animation: 'auroraA 22s ease-in-out infinite' }} />
      <div className="absolute top-[12%] right-[-20%] aspect-square w-[60%] rounded-full opacity-80 will-change-transform" style={{ background: 'radial-gradient(closest-side, var(--color-b2), rgba(255,255,255,0))', animation: 'auroraB 26s ease-in-out infinite' }} />
      <div className="absolute bottom-[-38%] left-[18%] aspect-square w-[70%] rounded-full opacity-80 will-change-transform" style={{ background: 'radial-gradient(closest-side, var(--color-b3), rgba(255,255,255,0))', animation: 'auroraC 30s ease-in-out infinite' }} />
      <div
        className="absolute inset-0"
        style={{
          backgroundImage: 'radial-gradient(rgba(15,23,42,0.13) 1px, transparent 1.4px)',
          backgroundSize: '28px 28px',
          maskImage: 'radial-gradient(ellipse 65% 55% at 50% 30%, #000 15%, transparent 75%)',
          WebkitMaskImage: 'radial-gradient(ellipse 65% 55% at 50% 30%, #000 15%, transparent 75%)',
        }}
      />
      <div className="absolute top-[-20%] bottom-[-20%] left-0 w-[34%] will-change-transform" style={{ background: 'linear-gradient(100deg, rgba(255,255,255,0), rgba(255,255,255,0.65) 50%, rgba(255,255,255,0))', animation: 'sweep 11s 1.5s cubic-bezier(.45,0,.25,1) infinite' }} />
      {FRAMES.map((f, i) => (
        <FloatingFrame key={i} f={f} />
      ))}
    </div>
  )
}

const AVATAR_COLORS = [
  ['#FDE68A', '#78350F'],
  ['#BFDBFE', '#1E3A8A'],
  ['#FBCFE8', '#831843'],
  ['#C7D2FE', '#312E81'],
] as const

// A made-up dashboard standing in for whatever the viewer records, with Reel's real recording frame and floating bar over it.
function ProductShot({ t }: { t: Dict }) {
  const m = t.hero.mock
  const corner = 'absolute h-5 w-5 border-rec'
  return (
    <div
      className="relative mt-[clamp(44px,6vw,72px)] box-border w-full max-w-[1080px] rounded-[30px] border border-white/95 bg-white/78 p-3 text-left"
      style={{ boxShadow: '0 50px 120px var(--color-glow-soft), 0 10px 30px rgba(0,0,0,0.06)', animation: 'up 1.1s .45s var(--ease-soft) both' }}
    >
      <div aria-hidden="true" className="relative overflow-hidden rounded-[20px] bg-white shadow-[0_1px_2px_rgba(0,0,0,0.06)]">
        <div className="flex h-11 items-center gap-2 border-b border-mock-line bg-[#FBFBFC] px-4">
          <span className="h-[11px] w-[11px] rounded-full bg-[#FF5F57]" />
          <span className="h-[11px] w-[11px] rounded-full bg-[#FEBC2E]" />
          <span className="h-[11px] w-[11px] rounded-full bg-[#28C840]" />
          <div className="flex min-w-0 flex-1 justify-center">
            <span className="flex h-[26px] min-w-0 items-center gap-1.5 truncate rounded-lg bg-[#F1F2F4] px-3.5 text-xs text-[#5B6470]">{m.url}</span>
          </div>
          <span className="w-[60px] max-sm:hidden" />
        </div>
        <div className="flex h-[clamp(360px,46vw,540px)]">
          <div className="sb box-border flex w-[19%] min-w-[150px] flex-col gap-1 border-r border-mock-line bg-[#FCFCFD] px-3.5 py-[18px]">
            <div className="flex items-center gap-2 px-2 pb-4 text-sm font-extrabold text-mock-ink">
              <span className="flex h-6 w-6 items-center justify-center rounded-[7px] bg-mock-ink">
                <span className="h-[9px] w-[9px] rotate-45 rounded-[2px] bg-white" />
              </span>
              {m.app}
            </div>
            {m.menu.map((item, i) => (
              <span key={item} className={`flex h-[34px] items-center gap-2.5 rounded-[9px] px-2.5 text-[13px] ${i === 0 ? 'bg-[#F1F3F5] font-bold text-mock-ink' : 'font-semibold text-[#5B6470]'}`}>
                <span className={`h-[15px] w-[15px] rounded-[4px] border-2 ${i === 0 ? 'border-mock-ink' : 'border-[#9AA1AB]'}`} />
                {item}
              </span>
            ))}
          </div>
          <div className="box-border flex min-w-0 flex-1 flex-col gap-4 bg-white px-4 py-5 sm:px-6">
            <div className="flex items-center gap-2.5">
              <span className="text-lg font-extrabold text-mock-ink">{m.menu[0]}</span>
              <span className="flex-1" />
              <span className="flex h-[30px] items-center rounded-lg border border-[#E5E7EB] px-3 text-xs font-semibold text-[#374151]">{m.period}</span>
              <span className="flex max-sm:hidden">
                {m.people.slice(0, 3).map((p, i) => (
                  <span key={p.name} className="flex h-7 w-7 items-center justify-center rounded-full border-2 border-white text-[11px] font-extrabold" style={{ background: AVATAR_COLORS[i]?.[0], color: AVATAR_COLORS[i]?.[1], marginLeft: i ? -8 : 0 }}>
                    {p.initial}
                  </span>
                ))}
              </span>
            </div>
            <div className="kpi grid grid-cols-3 gap-3">
              {m.kpis.map((k) => (
                <div key={k.label} className="rounded-xl border border-mock-line px-4 py-3.5">
                  <div className="text-xs font-semibold text-mock-muted">{k.label}</div>
                  <div className="mt-1.5 flex flex-wrap items-baseline gap-x-2 gap-y-1">
                    <span className="text-[22px] font-extrabold text-mock-ink">{k.value}</span>
                    <span className={`rounded-md px-1.5 py-0.5 text-[11px] font-bold ${k.up ? 'bg-[#D1FAE5] text-[#047857]' : 'bg-[#FEE2E2] text-[#B91C1C]'}`}>{k.delta}</span>
                  </div>
                </div>
              ))}
            </div>
            <div className="flex min-h-0 flex-1 gap-3">
              <div className="relative box-border flex min-w-0 flex-[1.7] flex-col rounded-xl border border-mock-line px-4 py-3.5">
                <div className="flex items-center gap-3 text-[13px] font-bold text-mock-ink">
                  {m.chart}
                  <span className="flex-1" />
                  <span className="flex items-center gap-1.5 text-[11px] font-semibold text-mock-muted">
                    <span className="h-2 w-2 rounded-[2px] bg-accent" />
                    {m.thisYear}
                  </span>
                  <span className="flex items-center gap-1.5 text-[11px] font-semibold text-mock-muted">
                    <span className="h-2 w-2 rounded-[2px] bg-[#D1D5DB]" />
                    {m.lastYear}
                  </span>
                </div>
                <svg viewBox="0 0 400 160" preserveAspectRatio="none" className="mt-2 w-full flex-1">
                  <defs>
                    <linearGradient id="hg" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0" stopColor="#0B5E73" stopOpacity="0.22" />
                      <stop offset="1" stopColor="#0B5E73" stopOpacity="0" />
                    </linearGradient>
                  </defs>
                  <path d="M0 40H400M0 80H400M0 120H400" stroke="#F1F2F4" strokeWidth="1" />
                  <path d="M0 120 C 40 112, 70 118, 100 104 S 160 96, 200 100 S 260 90, 300 92 S 360 84, 400 80" fill="none" stroke="#D1D5DB" strokeWidth="2" strokeDasharray="4 4" />
                  <path d="M0 118 C 40 108, 70 96, 100 98 S 150 70, 200 74 S 250 30, 290 28 S 350 52, 400 44 L400 160 L0 160 Z" fill="url(#hg)" />
                  <path d="M0 118 C 40 108, 70 96, 100 98 S 150 70, 200 74 S 250 30, 290 28 S 350 52, 400 44" fill="none" stroke="#0B5E73" strokeWidth="2.5" />
                  <circle cx="290" cy="28" r="5" fill="#FFFFFF" stroke="#0B5E73" strokeWidth="2.5" />
                </svg>
                <div className="mt-1 flex justify-between text-[10px] font-semibold text-mock-muted">
                  {m.months.map((mo) => (
                    <span key={mo}>{mo}</span>
                  ))}
                </div>
                <span className="absolute top-[22%] left-[66%] flex h-[22px] items-center rounded-md bg-mock-ink px-2 text-[11px] font-bold whitespace-nowrap text-white">{m.peak}</span>
              </div>
              <div className="orders box-border flex min-w-0 flex-1 flex-col gap-2.5 rounded-xl border border-mock-line px-4 py-3.5">
                <div className="text-[13px] font-bold text-mock-ink">{m.orders}</div>
                {m.people.map((p, i) => (
                  <div key={p.name} className="flex items-center gap-2.5">
                    <span className="flex h-[30px] w-[30px] shrink-0 items-center justify-center rounded-full text-xs font-extrabold" style={{ background: AVATAR_COLORS[i]?.[0], color: AVATAR_COLORS[i]?.[1] }}>
                      {p.initial}
                    </span>
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-xs font-bold text-mock-ink">{p.name}</div>
                      <div className="text-[11px] text-mock-muted">{p.time}</div>
                    </div>
                    <span className="text-xs font-bold text-mock-ink">{p.amount}</span>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>

        {/* Reel's recording frame: a dashed line with solid red corners around what is recorded. */}
        <div className="absolute top-[56px] right-3 bottom-3 left-3 min-[761px]:left-[calc(19%+12px)]" style={{ animation: 'fadein .6s 1.3s both' }}>
          <div className="absolute inset-0 rounded-[3px] border-[1.5px] border-dashed border-rec-soft shadow-[0_0_0_9999px_rgba(15,23,42,0.18)]" />
          <span className={`${corner} top-0 left-0 border-t-[3px] border-l-[3px]`} />
          <span className={`${corner} top-0 right-0 border-t-[3px] border-r-[3px]`} />
          <span className={`${corner} bottom-0 left-0 border-b-[3px] border-l-[3px]`} />
          <span className={`${corner} right-0 bottom-0 border-r-[3px] border-b-[3px]`} />
        </div>
        {/* Click highlight and pointer, as Reel draws them when "Show clicks" is on. */}
        <span className="absolute top-[52%] left-[56%] h-[46px] w-[46px] rounded-full border-2 border-[#EAB308] bg-[rgba(250,204,21,0.35)]" style={{ animation: 'ripple 6s 2s ease-out infinite both' }} />
        <CursorIcon className="absolute top-[84%] left-[34%] drop-shadow-[0_2px_3px_rgba(0,0,0,0.3)]" style={{ animation: 'cur 6s 2s ease-in-out infinite both' }} />
      </div>
      {/* The real floating recording bar, captured from Reel. */}
      <img
        src="/shots/hud-bar-bottom.png"
        alt={t.hero.hudAlt}
        width={380}
        height={106}
        className="absolute bottom-[-52px] left-1/2 w-[min(380px,86%)] max-w-none select-none"
        style={{ transform: 'translateX(-50%)', animation: 'floaty 5s ease-in-out infinite' }}
        draggable={false}
      />
    </div>
  )
}

export function Hero({ t }: { t: Dict }) {
  const ref = useRef<HTMLElement>(null)
  const [onScreen, setOnScreen] = useState(true)
  useEffect(() => {
    const el = ref.current
    if (!el || !('IntersectionObserver' in window)) return
    const io = new IntersectionObserver((entries) => setOnScreen(entries[0]?.isIntersecting ?? true), { threshold: 0 })
    io.observe(el)
    return () => io.disconnect()
  }, [])

  const p = t.hero.platforms
  return (
    <section id="top" ref={ref} aria-label="Reel" className="relative overflow-hidden px-4 pt-[clamp(56px,7vw,96px)] pb-[clamp(104px,10vw,140px)] sm:px-6">
      <HeroBackground paused={!onScreen} />
      <div className="relative mx-auto flex max-w-[1248px] flex-col items-center text-center">
        <a
          href={REPO_URL}
          className="flex h-[34px] max-w-full items-center gap-2.5 rounded-[17px] border border-black/7 bg-white/80 px-1.5 text-[13px] font-semibold text-ink no-underline shadow-[0_4px_14px_rgba(0,0,0,0.04)]"
          style={{ animation: 'up .8s .05s both' }}
        >
          <span className="flex h-6 shrink-0 items-center rounded-xl bg-accent px-2.5 text-xs font-bold whitespace-nowrap text-white">{t.hero.badgeTag}</span>
          <span className="truncate">{t.hero.badge}</span>
          <span aria-hidden="true" className="pr-2 text-muted">
            →
          </span>
        </a>
        <h1 className="mt-[26px] mb-0 text-[clamp(40px,6.4vw,88px)] leading-[1.08] font-extrabold tracking-[-0.025em] text-balance" style={{ animation: 'up .9s .12s var(--ease-soft) both' }}>
          {t.hero.titleLead}
          <span className="relative z-0 whitespace-nowrap text-accent">
            {t.hero.titleHi}
            <span aria-hidden="true" className="absolute right-[-2%] bottom-[6%] left-[-2%] z-[-1] h-[30%] rounded-lg bg-soft2" />
          </span>
        </h1>
        <p className="mt-[22px] mb-0 max-w-[30em] text-[clamp(16px,1.5vw,19px)] leading-[1.65] text-muted" style={{ animation: 'up .9s .2s both' }}>
          {t.hero.sub}
        </p>
        <div className="mt-8 flex flex-wrap justify-center gap-3" style={{ animation: 'up .9s .28s var(--ease-soft) both' }}>
          <a href="#download" className="btn flex h-[54px] items-center gap-2.5 rounded-[27px] bg-accent px-[26px] text-base font-bold text-white no-underline shadow-glow">
            <DownloadIcon />
            {t.hero.primary}
          </a>
          <a href={REPO_URL} className="btn flex h-[54px] items-center gap-2 rounded-[27px] border border-black/8 bg-white px-6 text-base font-semibold text-ink no-underline">
            <GitHubIcon />
            {t.hero.secondary}
          </a>
        </div>
        <div className="mt-[22px] flex flex-wrap items-center justify-center gap-x-5 gap-y-2 text-[13px] font-semibold text-muted" style={{ animation: 'up .9s .36s both' }}>
          <span className="flex items-center gap-1.5">
            <LaptopIcon />
            {p.mac}
          </span>
          <span className="flex items-center gap-1.5">
            <MonitorIcon />
            {p.windows}
            <span className="rounded-md bg-soft px-1.5 text-[11px] text-accent">{p.soon}</span>
          </span>
          <span className="flex items-center gap-1.5">
            <TerminalIcon />
            {p.linux}
            <span className="rounded-md bg-soft px-1.5 text-[11px] text-accent">{p.soon}</span>
          </span>
        </div>
        <ProductShot t={t} />
      </div>
    </section>
  )
}
