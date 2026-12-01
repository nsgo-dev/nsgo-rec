import type { ReactNode } from 'react'
import type { Dict } from '../i18n'
import { CheckIcon, PlayIcon } from './icons'
import { useTicker } from './useTicker'

function Step({ n, title, body, delay, children }: { n: number; title: string; body: string; delay: string; children: ReactNode }) {
  return (
    <li className={`reveal ${delay} lift flex flex-col gap-5 rounded-card border border-white/95 bg-white/80 px-3.5 pt-3.5 pb-6 shadow-[0_16px_40px_rgba(0,0,0,0.06)] backdrop-blur-lg`}>
      <div aria-hidden="true" className="relative aspect-[4/3] overflow-hidden rounded-[18px] bg-stage">
        {children}
      </div>
      <div className="flex gap-3.5 px-2">
        <span className="flex h-[34px] w-[34px] shrink-0 items-center justify-center rounded-full bg-accent font-extrabold text-white">{n}</span>
        <div>
          <h3 className="mt-0.5 mb-0 text-[21px] font-extrabold">{title}</h3>
          <p className="mt-1.5 mb-0 text-sm leading-relaxed text-muted">{body}</p>
        </div>
      </div>
    </li>
  )
}

function MiniApp() {
  return (
    <div className="absolute inset-x-[6%] inset-y-[7%] overflow-hidden rounded-[10px] bg-white shadow-[0_6px_18px_rgba(0,0,0,0.08)]">
      <div className="flex h-3.5 items-center gap-[3px] border-b border-mock-line bg-[#FBFBFC] px-1.5">
        <span className="h-[5px] w-[5px] rounded-full bg-[#FF5F57]" />
        <span className="h-[5px] w-[5px] rounded-full bg-[#FEBC2E]" />
        <span className="h-[5px] w-[5px] rounded-full bg-[#28C840]" />
      </div>
      <div className="flex h-[calc(100%-14px)]">
        <div className="box-border flex w-1/5 flex-col gap-1.5 border-r border-mock-line px-1.5 py-2">
          <span className="h-[5px] rounded-[3px] bg-[#E5E7EB]" />
          <span className="h-[5px] w-[70%] rounded-[3px] bg-[#E5E7EB]" />
          <span className="h-[5px] w-[80%] rounded-[3px] bg-[#E5E7EB]" />
        </div>
        <div className="flex flex-1 flex-col gap-1.5 p-2">
          <div className="flex gap-[5px]">
            <span className="h-[18px] flex-1 rounded border border-mock-line" />
            <span className="h-[18px] flex-1 rounded border border-mock-line" />
            <span className="h-[18px] flex-1 rounded border border-mock-line" />
          </div>
          <svg viewBox="0 0 200 70" preserveAspectRatio="none" className="w-full flex-1">
            <path d="M0 60 C 30 52, 50 40, 80 44 S 130 12, 160 14 S 190 26, 200 20" fill="none" stroke="#0B5E73" strokeWidth="2.5" />
          </svg>
        </div>
      </div>
    </div>
  )
}

// Mirrors the selection overlay: handles, the size badge and the aspect toolbar under the region.
function SelectStage({ t }: { t: Dict }) {
  const handle = 'absolute h-2 w-2 rounded-[2px] border-2 border-accent bg-white'
  return (
    <>
      <MiniApp />
      <div className="absolute top-[16%] left-[14%] h-[56%] w-[72%] rounded border-2 border-accent shadow-[0_0_0_9999px_rgba(15,23,42,0.42)]" style={{ animation: 'selbreath 4.5s ease-in-out infinite' }}>
        <span className={`${handle} -top-[5px] -left-[5px]`} />
        <span className={`${handle} -top-[5px] -right-[5px]`} />
        <span className={`${handle} -bottom-[5px] -left-[5px]`} />
        <span className={`${handle} -right-[5px] -bottom-[5px]`} />
        <span className="absolute -top-6 -left-0.5 flex h-[18px] items-center rounded bg-accent px-1.5 font-mono text-[10px] whitespace-nowrap text-white">1440 × 810</span>
      </div>
      <div className="absolute bottom-[6%] left-1/2 flex h-[34px] -translate-x-1/2 items-center gap-[3px] rounded-[17px] bg-white px-1 whitespace-nowrap shadow-[0_8px_20px_rgba(0,0,0,0.2)]">
        {[t.how.select.free, '16:9', '9:16', '1:1', '4:3'].map((label) => (
          <span key={label} className={`flex h-6 items-center rounded-xl px-[7px] text-[10px] font-bold ${label === '16:9' ? 'bg-[#F3F4F6] text-mock-ink' : 'text-[#4B5563]'}`}>
            {label}
          </span>
        ))}
        <span className="mx-0.5 h-4 w-px bg-[#E5E7EB]" />
        <span className="flex h-6 items-center gap-1 rounded-xl bg-rec px-2 text-[10px] font-bold text-white">
          <span className="h-1.5 w-1.5 rounded-full bg-white" />
          {t.how.select.record}
        </span>
      </div>
    </>
  )
}

// Mirrors the countdown: the ring around the seconds left inside the dashed recording frame.
function CountdownStage({ t }: { t: Dict }) {
  const sec = useTicker()
  const left = 3 - (sec % 3)
  return (
    <>
      <div className="absolute inset-x-[6%] inset-y-[7%] rounded-[10px] bg-white shadow-[0_6px_18px_rgba(0,0,0,0.08)]" />
      <div className="absolute inset-0 flex flex-col items-center justify-center gap-3.5 bg-[rgba(15,23,42,0.45)]">
        <div className="absolute inset-x-[10%] inset-y-[12%] border-[1.5px] border-dashed border-rec-soft" />
        <div className="relative flex aspect-square w-[34%] items-center justify-center">
          <svg viewBox="0 0 100 100" className="absolute inset-0 h-full w-full">
            <circle cx="50" cy="50" r="46" fill="#FFFFFF" />
            <circle key={`r${sec}`} cx="50" cy="50" r="46" fill="none" stroke="#E11D48" strokeWidth="5" strokeLinecap="round" strokeDasharray="289" transform="rotate(-90 50 50)" style={{ animation: 'ring 1s linear both' }} />
          </svg>
          <span className="relative font-mono text-[clamp(34px,4vw,52px)] font-semibold text-mock-ink">
            <span key={`n${sec}`} className="inline-block" style={{ animation: 'num 1s var(--ease-soft) both' }}>
              {left}
            </span>
          </span>
        </div>
        <div className="relative flex gap-1.5">
          <span className="flex h-[26px] items-center gap-[5px] rounded-[13px] bg-mock-ink px-2.5 text-[11px] font-bold text-white">
            {t.how.countdown.startNow}
            <span className="font-mono text-[10px] opacity-70">{t.how.countdown.space}</span>
          </span>
          <span className="flex h-[26px] items-center gap-[5px] rounded-[13px] bg-white px-2.5 text-[11px] font-bold text-mock-ink">
            {t.how.countdown.cancel}
            <span className="font-mono text-[10px] text-mock-muted">Esc</span>
          </span>
        </div>
      </div>
    </>
  )
}

// Mirrors the processing panel: preview, trim handles, MP4/GIF and Save.
function SaveStage({ t }: { t: Dict }) {
  return (
    <div className="absolute inset-0 flex items-center justify-center">
      <div className="box-border flex w-[86%] flex-col gap-2 rounded-xl bg-white p-2.5 shadow-[0_12px_28px_rgba(0,0,0,0.14)]">
        <div className="flex items-center gap-1.5 rounded-lg bg-bg px-2 py-1 text-[11px] font-extrabold text-mock-ink">
          {t.how.save.name}
          <span className="flex-1" />
          <span className="font-mono text-[9px] font-medium text-mock-muted">1440×810 · 60fps</span>
        </div>
        <div className="relative flex aspect-[16/7] items-center justify-center rounded-lg bg-[linear-gradient(135deg,var(--color-soft),var(--color-soft2))]">
          <span className="flex h-[26px] w-[26px] items-center justify-center rounded-full bg-[rgba(17,24,39,0.75)] text-white">
            <PlayIcon size={10} />
          </span>
          <span className="absolute bottom-[5px] left-1.5 rounded-[3px] bg-white/80 px-1 py-px font-mono text-[9px] font-semibold text-mock-ink">00:00 / 02:06</span>
        </div>
        <div className="relative h-[18px] rounded-[5px] bg-[#F3F4F6]">
          <div className="absolute top-0 bottom-0 rounded-[5px] border-2 border-accent" style={{ animation: 'trimF 4s ease-in-out infinite' }} />
        </div>
        <div className="flex gap-1.5">
          <span className="flex h-[26px] flex-1 items-center rounded-[13px] bg-[#F3F4F6] p-0.5 text-[10px] font-bold text-mock-ink">
            <span className="flex h-full flex-1 items-center justify-center rounded-[11px] bg-white shadow-sm">MP4</span>
            <span className="flex flex-1 items-center justify-center text-mock-muted">GIF</span>
          </span>
          <span className="flex h-[26px] flex-[1.2] items-center justify-center gap-1 rounded-[13px] bg-ink text-[10px] font-bold text-white">
            {t.how.save.save}
            <span className="rounded bg-white/20 px-1 font-mono text-[9px]">↩</span>
          </span>
        </div>
      </div>
      <span className="absolute top-[7%] left-1/2 flex h-6 items-center gap-[5px] rounded-xl bg-mock-ink px-2.5 text-[10px] font-bold whitespace-nowrap text-white" style={{ animation: 'toastloop 4s ease-in-out infinite' }}>
        <CheckIcon className="text-[#34D399]" />
        {t.how.save.toast}
      </span>
    </div>
  )
}

export function HowItWorks({ t }: { t: Dict }) {
  return (
    <section id="how" className="relative overflow-hidden bg-[linear-gradient(180deg,#FFFFFF,var(--color-bg))]">
      <div aria-hidden="true" className="absolute top-[20%] left-[-200px] h-[520px] w-[520px] rounded-full bg-b2 opacity-40 blur-[110px]" />
      <div aria-hidden="true" className="absolute right-[-200px] bottom-0 h-[520px] w-[520px] rounded-full bg-b1 opacity-40 blur-[110px]" />
      <div className="relative mx-auto flex max-w-[1248px] flex-col gap-12 px-4 py-[104px] sm:px-6">
        <div className="reveal flex flex-col items-center gap-3.5 text-center">
          <span className="flex h-7 items-center rounded-[14px] bg-soft px-3 text-[13px] font-bold text-accent">{t.how.eyebrow}</span>
          <h2 className="m-0 text-[clamp(32px,4.2vw,56px)] font-extrabold tracking-[-0.025em]">{t.how.title}</h2>
        </div>
        <ol className="m-0 grid list-none grid-cols-[repeat(auto-fit,minmax(min(300px,100%),1fr))] gap-6 p-0">
          <Step n={1} title={t.how.select.title} body={t.how.select.body} delay="r1">
            <SelectStage t={t} />
          </Step>
          <Step n={2} title={t.how.countdown.title} body={t.how.countdown.body} delay="r2">
            <CountdownStage t={t} />
          </Step>
          <Step n={3} title={t.how.save.title} body={t.how.save.body} delay="r3">
            <SaveStage t={t} />
          </Step>
        </ol>
      </div>
    </section>
  )
}
