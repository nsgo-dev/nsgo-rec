export function SectionHead({ eyebrow, title, small = false }: { eyebrow: string; title: string; small?: boolean }) {
  return (
    <div className="reveal flex flex-col items-center gap-3.5 text-center">
      <span className="flex h-7 items-center rounded-[14px] bg-soft px-3 text-[13px] font-bold text-accent">{eyebrow}</span>
      <h2 className={`m-0 font-extrabold tracking-[-0.025em] text-balance ${small ? 'text-[clamp(30px,4vw,52px)]' : 'text-[clamp(32px,4.2vw,56px)]'}`}>{title}</h2>
    </div>
  )
}
