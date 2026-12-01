import type { Dict } from '../i18n'
import { CheckIcon, DownloadIcon } from './icons'
import { clock, useTicker } from './useTicker'

export function Cta({ t }: { t: Dict }) {
  const time = clock(useTicker())
  const chip = 'absolute flex items-center rounded-[19px] bg-white text-xs font-bold text-mock-ink shadow-[0_12px_28px_rgba(0,0,0,0.10)] max-md:hidden'
  return (
    <section className="mx-auto max-w-[1248px] px-4 pb-[104px] sm:px-6">
      <div className="reveal relative flex flex-col items-center gap-7 overflow-hidden rounded-[40px] border border-line bg-white px-6 py-[clamp(56px,8vw,96px)] text-center" style={{ boxShadow: '0 30px 80px var(--color-glow-soft)' }}>
        <div aria-hidden="true" className="absolute top-[-120px] left-[-120px] h-[420px] w-[420px] rounded-full bg-b1 opacity-60 blur-[90px]" style={{ animation: 'driftA 14s ease-in-out infinite' }} />
        <div aria-hidden="true" className="absolute right-[-120px] bottom-[-140px] h-[420px] w-[420px] rounded-full bg-b2 opacity-60 blur-[90px]" style={{ animation: 'driftB 16s ease-in-out infinite' }} />
        <div aria-hidden="true" className={`${chip} top-[22%] left-[7%] h-[34px] gap-[7px] px-3 font-mono font-semibold`} style={{ transform: 'rotate(-6deg)', animation: 'floatsm 4s ease-in-out infinite' }}>
          <span className="h-2 w-2 rounded-full bg-rec" style={{ animation: 'pulse 1.2s infinite' }} />
          {time}
        </div>
        <div aria-hidden="true" className={`${chip} top-[20%] right-[7%] h-[38px] gap-2 pr-3 pl-1.5`} style={{ transform: 'rotate(5deg)', animation: 'floatsm 4.6s .4s ease-in-out infinite' }}>
          <span className="flex h-[26px] w-[26px] items-center justify-center rounded-[13px] bg-accent text-white">
            <CheckIcon size={12} />
          </span>
          {t.cta.saved}
        </div>
        <div aria-hidden="true" className={`${chip} bottom-[16%] left-[12%] h-10 gap-2 px-3 font-mono`} style={{ transform: 'rotate(4deg)', animation: 'floatsm 5s .8s ease-in-out infinite' }}>
          <span className="rounded bg-mock-ink px-1.5 py-0.5 text-[10px] text-white">GIF</span>
          {t.cta.gif}
        </div>
        <div aria-hidden="true" className={`${chip} right-[12%] bottom-[18%] h-10 gap-1 px-1.5`} style={{ transform: 'rotate(-4deg)', animation: 'floatsm 4.2s 1.2s ease-in-out infinite' }}>
          <span className="flex h-7 w-7 items-center justify-center rounded-[14px] bg-rec">
            <span className="h-[9px] w-[9px] rounded-[2px] bg-white" />
          </span>
          <span className="flex h-7 w-7 items-center justify-center">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="#374151" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round">
              <path d="M3 12a9 9 0 1 0 3-6.7L3 8" />
              <path d="M3 3v5h5" />
            </svg>
          </span>
          <span className="flex h-7 w-7 items-center justify-center">
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="#374151" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3" />
            </svg>
          </span>
        </div>
        <span aria-hidden="true" className="relative flex h-[72px] w-[72px] items-center justify-center overflow-hidden rounded-3xl bg-white shadow-[0_14px_34px_var(--color-glow)]">
          <img src="/icon-256.png" alt="" width={72} height={72} className="h-full w-full" />
        </span>
        <h2 className="relative m-0 text-[clamp(32px,4.4vw,60px)] leading-[1.15] font-extrabold tracking-[-0.025em] text-balance">{t.cta.title}</h2>
        <p className="relative mt-[-8px] mb-0 text-[17px] text-muted">{t.cta.sub}</p>
        <a href="#download" className="btn relative flex h-[58px] items-center gap-2.5 rounded-[29px] bg-accent px-[30px] text-[17px] font-bold text-white no-underline" style={{ boxShadow: '0 14px 34px var(--color-glow)' }}>
          <DownloadIcon />
          {t.cta.button}
        </a>
      </div>
    </section>
  )
}
