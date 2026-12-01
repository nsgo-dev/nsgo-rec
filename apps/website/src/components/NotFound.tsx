import { Link } from '@tanstack/react-router'
import { DICTS } from '../i18n'
import { Mark } from './Mark'

// Shown for every unknown path in both languages, so the prerendered 404.html matches whatever URL it is served at.
export function NotFound() {
  const en = DICTS.en.notFound
  const zh = DICTS.zh.notFound
  return (
    <main className="relative flex min-h-screen flex-col items-center justify-center gap-6 overflow-hidden bg-bg px-6 text-center text-ink">
      <div aria-hidden="true" className="absolute top-[10%] left-[-10%] h-[420px] w-[420px] rounded-full bg-b1 opacity-50 blur-[100px]" />
      <div aria-hidden="true" className="absolute right-[-10%] bottom-[5%] h-[420px] w-[420px] rounded-full bg-b2 opacity-50 blur-[100px]" />
      <Mark size={56} className="relative" />
      <p className="relative m-0 font-mono text-sm font-semibold text-accent">404</p>
      <h1 className="relative m-0 text-[clamp(32px,5vw,56px)] font-extrabold tracking-[-0.025em]">
        {en.title}
        <span className="mt-2 block text-[0.6em] text-muted" lang="zh-CN">
          {zh.title}
        </span>
      </h1>
      <p className="relative m-0 text-muted">
        {en.body} <span lang="zh-CN">{zh.body}</span>
      </p>
      <div className="relative flex flex-wrap justify-center gap-3">
        <Link to="/" className="btn flex h-12 items-center rounded-3xl bg-accent px-6 font-bold text-white no-underline shadow-glow">
          {en.back}
        </Link>
        <Link to="/zh/" lang="zh-CN" className="btn flex h-12 items-center rounded-3xl border border-black/10 bg-white px-6 font-bold text-ink no-underline">
          {zh.back}
        </Link>
      </div>
    </main>
  )
}
