import { ZOOM_ISSUE_URL, type Dict } from '../i18n'
import { ArrowIcon, EyeIcon, MonitorIcon, PlayIcon, TerminalIcon } from './icons'
import { SectionHead } from './SectionHead'

export function Chips({ t }: { t: Dict }) {
  const chip = (tag: string) => (
    <span key={tag} className="flex h-11 items-center gap-2.5 rounded-[22px] border border-black/7 bg-white/80 px-5 text-[15px] font-bold whitespace-nowrap text-ink">
      <span aria-hidden="true" className="h-2 w-2 rounded-full bg-accent" />
      {tag}
    </span>
  )
  return (
    <section aria-label={t.chips.aria} className="chips overflow-hidden pt-2 pb-6">
      <div className="track">
        <div className="flex gap-3.5">{t.chips.tags.map(chip)}</div>
        <div aria-hidden="true" className="flex gap-3.5">
          {t.chips.tags.map(chip)}
        </div>
      </div>
    </section>
  )
}

const cardBase = 'lift overflow-hidden rounded-card border border-line bg-white shadow-card'
const stageBase = 'relative h-[280px] overflow-hidden bg-[linear-gradient(180deg,var(--color-soft),#FFFFFF)]'

function CardText({ title, body }: { title: string; body: string }) {
  return (
    <div className="px-6 pt-5 pb-6">
      <h3 className="m-0 text-xl font-extrabold">{title}</h3>
      <p className="mt-1.5 mb-0 text-sm text-muted">{body}</p>
    </div>
  )
}

function Key({ label, active, delay, wide, mono }: { label: string; active?: boolean; delay?: string; wide?: boolean; mono?: boolean }) {
  const shape = `flex h-[52px] items-center justify-center rounded-xl ${wide ? 'col-span-2' : ''}`
  if (!active) return <span className={`${shape} bg-[#F3F4F6] text-base font-bold text-[#C4C8CE] shadow-[0_4px_0_#E5E7EB]`}>{label}</span>
  return (
    <span
      className={`${shape} border-[1.5px] border-accent bg-white font-bold text-ink ${mono ? 'font-mono text-lg' : 'text-base'}`}
      style={{ boxShadow: '0 5px 0 #D1D5DB, 0 8px 18px var(--color-glow-soft)', animation: `keypress 3s ${delay ?? '0s'} ease-in-out infinite` }}
    >
      {label}
    </span>
  )
}

function ShortcutCard({ t }: { t: Dict }) {
  return (
    <article className={`reveal ${cardBase}`}>
      <div aria-hidden="true" className={`${stageBase} flex flex-col items-center justify-center gap-[26px]`}>
        <div className="grid grid-cols-[repeat(5,52px)] gap-2 max-[400px]:scale-90" style={{ transform: 'perspective(600px) rotateX(18deg)' }}>
          <Key label="Q" />
          <Key label="W" />
          <Key label="E" />
          <Key label="R" active mono delay=".24s" />
          <Key label="T" />
          <Key label="⇧ shift" active wide />
          <Key label="⌥" active delay=".12s" />
          <Key label="D" />
          <Key label="F" />
        </div>
        <div className="flex h-10 items-center gap-2.5 rounded-[20px] bg-mock-ink pr-3.5 pl-2.5 text-[13px] font-bold text-white shadow-[0_12px_26px_rgba(0,0,0,0.18)]">
          <span className="relative flex h-5 w-5 items-center justify-center">
            <span className="absolute inset-0 rounded-full border-2 border-rec" style={{ animation: 'ringgo 3s .5s ease-out infinite' }} />
            <span className="h-2.5 w-2.5 rounded-full bg-rec" />
          </span>
          {t.features.shortcut.start}
          <span className="font-mono opacity-60">⌥⇧R</span>
        </div>
      </div>
      <CardText title={t.features.shortcut.title} body={t.features.shortcut.body} />
    </article>
  )
}

function MiniScreen({ withBar }: { withBar: boolean }) {
  return (
    <>
      <div className="absolute top-[28%] right-[8%] left-[8%] flex gap-[6%]">
        <span className="h-[22px] flex-1 rounded-[5px] border border-mock-line" />
        <span className="h-[22px] flex-1 rounded-[5px] border border-mock-line" />
        <span className="h-[22px] flex-1 rounded-[5px] border border-mock-line" />
      </div>
      <svg viewBox="0 0 200 60" preserveAspectRatio="none" className="absolute top-[52%] left-[8%] h-[24%] w-[84%]">
        <path d="M0 50 C 30 44, 50 30, 80 34 S 130 8, 160 10 S 190 20, 200 16" fill="none" stroke="#0B5E73" strokeWidth="2.5" />
      </svg>
      {withBar && (
        // Reel's floating bar in miniature: grip, red dot, time, stop, restart, discard.
        <div className="absolute bottom-[7%] left-1/2 flex h-6 -translate-x-1/2 items-center gap-[5px] rounded-xl bg-white px-1.5 shadow-[0_6px_16px_rgba(0,0,0,0.18)] outline-2 outline-offset-2 outline-accent">
          <span className="ml-0.5 h-1.5 w-1.5 rounded-full bg-rec" />
          <span className="font-mono text-[9px] font-semibold text-mock-ink">01:24</span>
          <span className="h-4 w-4 rounded-lg bg-rec" />
          <span className="h-4 w-4 rounded-lg bg-soft" />
          <span className="h-4 w-4 rounded-lg bg-soft" />
        </div>
      )}
    </>
  )
}

function CleanCard({ t }: { t: Dict }) {
  return (
    <article className={`reveal r2 ${cardBase} min-[861px]:col-span-2`}>
      <div aria-hidden="true" className={`${stageBase} flex items-center justify-center gap-[5%] px-[6%]`}>
        <div className="flex max-w-[300px] flex-1 flex-col items-center gap-2.5">
          <div className="relative aspect-[16/10] w-full overflow-hidden rounded-[14px] bg-white shadow-[0_16px_36px_rgba(0,0,0,0.10)]">
            <div className="flex h-[18px] items-center gap-1 border-b border-mock-line bg-[#FBFBFC] px-2">
              <span className="h-1.5 w-1.5 rounded-full bg-[#FF5F57]" />
              <span className="h-1.5 w-1.5 rounded-full bg-[#FEBC2E]" />
              <span className="h-1.5 w-1.5 rounded-full bg-[#28C840]" />
            </div>
            <MiniScreen withBar />
          </div>
          <span className="flex h-[26px] items-center gap-1.5 rounded-[13px] border border-black/7 bg-white px-3 text-xs font-bold whitespace-nowrap text-ink">
            <EyeIcon />
            {t.features.clean.yours}
          </span>
        </div>
        <svg width="60" height="24" viewBox="0 0 60 24" fill="none" stroke="#0B5E73" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" className="mb-9 shrink-0 max-sm:w-8">
          <path d="M4 12h44" strokeDasharray="6 6" style={{ animation: 'dashflow 1s linear infinite' }} />
          <path d="M44 5l8 7-8 7" />
        </svg>
        <div className="flex max-w-[300px] flex-1 flex-col items-center gap-2.5">
          <div className="relative box-border aspect-[16/10] w-full overflow-hidden rounded-[14px] bg-mock-ink p-1.5 shadow-[0_16px_36px_rgba(0,0,0,0.16)]">
            <div className="relative h-full w-full overflow-hidden rounded-[9px] bg-white">
              <MiniScreen withBar={false} />
            </div>
            <div className="absolute right-1.5 bottom-1.5 left-1.5 flex h-[22px] items-center gap-1.5 rounded-b-[9px] bg-[linear-gradient(0deg,rgba(0,0,0,0.55),rgba(0,0,0,0))] px-2 text-white">
              <PlayIcon size={9} />
              <span className="relative h-[3px] flex-1 overflow-hidden rounded-sm bg-white/35">
                <span className="absolute top-0 bottom-0 left-0 bg-white" style={{ animation: 'prog 3s linear infinite' }} />
              </span>
              <span className="font-mono text-[8px]">01:24</span>
            </div>
          </div>
          <span className="flex h-[26px] items-center gap-1.5 rounded-[13px] bg-accent px-3 text-xs font-bold whitespace-nowrap text-white">
            <PlayIcon />
            {t.features.clean.theirs}
          </span>
        </div>
      </div>
      <CardText title={t.features.clean.title} body={t.features.clean.body} />
    </article>
  )
}

function TrimCard({ t }: { t: Dict }) {
  return (
    <article className={`reveal ${cardBase} min-[861px]:col-span-2`}>
      <div className={`${stageBase} flex items-end justify-center px-[7%] pt-7`}>
        <img
          src="/shots/editor-default.png"
          alt={t.features.trim.alt}
          width={880}
          height={688}
          loading="lazy"
          className="h-auto w-full max-w-[560px] rounded-t-2xl border border-b-0 border-black/6 bg-white shadow-[0_16px_36px_rgba(0,0,0,0.10)]"
        />
      </div>
      <CardText title={t.features.trim.title} body={t.features.trim.body} />
    </article>
  )
}

function PanelCard({ t }: { t: Dict }) {
  return (
    <article className={`reveal r2 ${cardBase}`}>
      <div className={`${stageBase} flex items-start justify-center pt-5`}>
        <img src="/shots/tray-panel-default.png" alt={t.features.panel.alt} width={388} height={501} loading="lazy" className="h-auto w-[250px]" />
      </div>
      <CardText title={t.features.panel.title} body={t.features.panel.body} />
    </article>
  )
}

// What came after the first features: zoom, and Windows and Linux, which lead to their downloads.
function Added({ t }: { t: Dict }) {
  const s = t.features.added
  const item = 'flex items-center gap-2 rounded-[18px] border border-accent/25 bg-white/70 px-4 py-2.5 text-[15px] font-bold text-ink'
  return (
    <div className="reveal flex flex-wrap items-center justify-center gap-3">
      <span className="flex h-7 items-center rounded-[14px] bg-accent px-3 text-[13px] font-bold text-white">{s.label}</span>
      <a href={ZOOM_ISSUE_URL} className={`${item} nl no-underline`}>
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
          <circle cx="11" cy="11" r="7" />
          <path d="M20 20l-4-4M11 8v6M8 11h6" />
        </svg>
        {s.zoom}
        <span className="flex items-center gap-1 text-[13px] font-semibold whitespace-nowrap text-accent">
          {s.issue}
          <ArrowIcon size={12} />
        </span>
      </a>
      <a href="#download" className={`${item} nl no-underline`}>
        <MonitorIcon />
        {s.windows}
      </a>
      <a href="#download" className={`${item} nl no-underline`}>
        <TerminalIcon />
        {s.linux}
      </a>
    </div>
  )
}

export function Features({ t }: { t: Dict }) {
  return (
    <section id="features" className="mx-auto flex max-w-[1248px] flex-col gap-12 px-4 pt-[104px] pb-24 sm:px-6">
      <SectionHead eyebrow={t.features.eyebrow} title={t.features.title} />
      <div className="grid grid-cols-1 gap-5 min-[861px]:grid-cols-3">
        <ShortcutCard t={t} />
        <CleanCard t={t} />
        <TrimCard t={t} />
        <PanelCard t={t} />
      </div>
      <Added t={t} />
    </section>
  )
}
