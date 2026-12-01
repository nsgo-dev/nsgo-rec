import type { ReactNode } from 'react'
import type { Dict } from '../i18n'
import { CheckIcon, EyeIcon, PlayIcon } from './icons'
import { SectionHead } from './SectionHead'

function Scene({ title, body, delay, children }: { title: string; body: string; delay: string; children: ReactNode }) {
  return (
    <div className={`reveal ${delay} lift overflow-hidden rounded-3xl border border-line bg-white shadow-card`}>
      <div aria-hidden="true" className="flex h-[200px] items-center justify-center bg-[linear-gradient(180deg,var(--color-soft),#FFFFFF)] px-[18px]">
        {children}
      </div>
      <div className="px-[22px] pt-[18px] pb-[22px]">
        <h3 className="m-0 text-lg font-extrabold">{title}</h3>
        <p className="mt-1 mb-0 text-sm text-muted">{body}</p>
      </div>
    </div>
  )
}

function DemoStage() {
  return (
    <div className="w-full overflow-hidden rounded-xl bg-mock-ink shadow-[0_14px_30px_rgba(0,0,0,0.18)]">
      <div className="relative flex aspect-[16/8] items-center justify-center bg-[linear-gradient(135deg,var(--color-b1),var(--color-b3))]">
        <div className="absolute top-[14%] left-[8%] box-border flex h-[56%] w-[44%] flex-col gap-1 rounded-md bg-white p-1.5 shadow-[0_4px_10px_rgba(0,0,0,0.1)]">
          <span className="h-[5px] w-[60%] rounded-[3px] bg-mock-ink" />
          <span className="h-1 rounded-sm bg-[#E5E7EB]" />
          <span className="h-1 w-[80%] rounded-sm bg-[#E5E7EB]" />
          <span className="mt-auto h-3 w-1/2 rounded bg-accent" />
        </div>
        <span className="relative flex h-[38px] w-[38px] items-center justify-center rounded-full bg-white/92 text-mock-ink shadow-[0_6px_14px_rgba(0,0,0,0.2)]">
          <PlayIcon size={13} />
        </span>
      </div>
      <div className="flex items-center gap-2 px-2.5 py-2">
        <span className="relative h-1 flex-1 rounded-sm bg-white/20">
          <span className="absolute top-0 bottom-0 left-0 rounded-sm bg-white" style={{ animation: 'prog 6s linear infinite' }} />
        </span>
        <span className="font-mono text-[10px] text-[#D1D5DB]">02:31</span>
      </div>
    </div>
  )
}

function BugStage({ t }: { t: Dict }) {
  const b = t.scenes.bug
  return (
    <div className="box-border flex w-full flex-col gap-2 rounded-xl bg-white p-3 shadow-[0_14px_30px_rgba(0,0,0,0.10)]">
      <div className="flex items-center gap-1.5">
        <span className="flex h-[18px] items-center rounded-[5px] bg-[#FEE2E2] px-1.5 text-[10px] font-extrabold text-[#B91C1C]">{b.tag}</span>
        <span className="font-mono text-[10px] text-mock-muted">#482</span>
        <span className="flex-1" />
        <span className="flex h-[18px] items-center rounded-[5px] bg-[#FEF3C7] px-1.5 text-[10px] font-bold text-[#92400E]">{b.status}</span>
      </div>
      <div className="text-[13px] font-extrabold text-mock-ink">{b.issue}</div>
      <div className="relative flex items-center gap-2 rounded-lg border border-[#F3F4F6] bg-[#F9FAFB] p-1.5">
        <span className="relative flex h-[38px] w-16 shrink-0 items-center justify-center rounded-[5px] bg-[linear-gradient(135deg,var(--color-soft),var(--color-soft2))] text-mock-ink">
          <PlayIcon size={10} />
          <span className="absolute top-[3px] right-[3px] h-3 w-3 rounded-full bg-rec" style={{ animation: 'shake 2.4s ease-in-out infinite' }} />
        </span>
        <div className="min-w-0">
          <div className="truncate text-[11px] font-bold text-mock-ink">{b.file}</div>
          <div className="text-[10px] text-mock-muted">00:48 · Reel</div>
        </div>
      </div>
      <div className="flex items-center gap-1.5 text-[10px] text-mock-muted">
        <span className="flex h-[18px] w-[18px] items-center justify-center rounded-full bg-[#BFDBFE] text-[9px] font-extrabold text-[#1E3A8A]">{b.initial}</span>
        {b.assignee}
      </div>
    </div>
  )
}

function DocsStage({ t }: { t: Dict }) {
  const d = t.scenes.docs
  return (
    <div className="relative box-border flex aspect-[16/10] w-full flex-col gap-[7px] rounded-xl bg-white px-4 py-3.5 shadow-[0_14px_30px_rgba(0,0,0,0.10)]">
      <span className="font-mono text-[10px] font-bold text-accent">{d.file}</span>
      <span className="text-[15px] font-extrabold text-mock-ink">{d.heading}</span>
      <span className="text-[10px] text-mock-muted">{d.para}</span>
      <div className="relative mt-auto flex h-[44%] w-[62%] items-center justify-center overflow-hidden rounded-md bg-[linear-gradient(135deg,var(--color-soft),var(--color-soft2))]">
        <span className="absolute top-[16%] left-[14%] h-[56%] w-[72%] rounded-[3px] border-[1.5px] border-accent" style={{ animation: 'selbreath 4.5s ease-in-out infinite' }} />
        <span className="absolute right-1 bottom-1 rounded-[3px] bg-mock-ink px-1 font-mono text-[8px] font-bold text-white">GIF</span>
      </div>
    </div>
  )
}

function AsyncStage({ t }: { t: Dict }) {
  const a = t.scenes.async
  return (
    <div className="w-full overflow-hidden rounded-xl bg-white shadow-[0_14px_30px_rgba(0,0,0,0.10)]">
      <div className="flex h-7 items-center gap-1.5 border-b border-[#F3F4F6] px-2.5 text-[11px] font-extrabold text-mock-ink">
        <span className="text-mock-muted">#</span>
        {a.channel}
      </div>
      <div className="flex flex-col gap-2 p-2.5">
        <div className="flex gap-2">
          <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-[#FBCFE8] text-[10px] font-extrabold text-[#831843]">{a.initial}</span>
          <div className="min-w-0 flex-1">
            <div className="text-[10px] font-extrabold text-mock-ink">
              {a.author} <span className="font-medium text-mock-muted">{a.time}</span>
            </div>
            <div className="mt-1 flex items-center gap-1.5 rounded-[7px] border border-[#E5E7EB] p-[5px]">
              <span className="flex h-7 w-11 items-center justify-center rounded bg-[linear-gradient(135deg,var(--color-b1),var(--color-b2))] text-mock-ink">
                <PlayIcon size={8} />
              </span>
              <span className="text-[10px] font-bold text-mock-ink">{a.clip}</span>
            </div>
          </div>
        </div>
        <div className="flex gap-1 pl-8">
          <span className="flex h-5 items-center gap-[3px] rounded-[10px] border border-soft2 bg-soft px-1.5 text-[10px] font-bold text-mock-ink">
            <EyeIcon size={10} />4
          </span>
          <span className="flex h-5 items-center gap-[3px] rounded-[10px] border border-[#E5E7EB] bg-[#F9FAFB] px-1.5 text-[10px] font-bold text-mock-ink" style={{ animation: 'checkpop 3s .6s ease-out infinite' }}>
            <CheckIcon className="text-[#047857]" />2
          </span>
        </div>
      </div>
    </div>
  )
}

export function Scenes({ t }: { t: Dict }) {
  const s = t.scenes
  return (
    <section className="mx-auto flex max-w-[1248px] flex-col gap-12 px-4 py-[104px] sm:px-6">
      <SectionHead eyebrow={s.eyebrow} title={s.title} small />
      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(260px,100%),1fr))] gap-5">
        <Scene title={s.demo.title} body={s.demo.body} delay="r1">
          <DemoStage />
        </Scene>
        <Scene title={s.bug.title} body={s.bug.body} delay="r2">
          <BugStage t={t} />
        </Scene>
        <Scene title={s.docs.title} body={s.docs.body} delay="r3">
          <DocsStage t={t} />
        </Scene>
        <Scene title={s.async.title} body={s.async.body} delay="r4">
          <AsyncStage t={t} />
        </Scene>
      </div>
    </section>
  )
}
