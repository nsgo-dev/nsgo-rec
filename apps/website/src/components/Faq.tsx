import { useId, useState } from 'react'
import type { Dict } from '../i18n'
import { PlusIcon } from './icons'
import { SectionHead } from './SectionHead'

export function Faq({ t }: { t: Dict }) {
  const [open, setOpen] = useState(0)
  const id = useId()
  return (
    <section id="faq" className="mx-auto flex max-w-[868px] flex-col gap-8 px-4 py-24 sm:px-6">
      <SectionHead eyebrow={t.faq.eyebrow} title={t.faq.title} small />
      <div className="reveal r2 flex flex-col gap-3">
        {t.faq.items.map(([q, a], i) => {
          const isOpen = open === i
          return (
            <div
              key={q}
              className={`rounded-[22px] border border-line transition-[background,box-shadow] duration-250 ${isOpen ? 'bg-white shadow-[0_16px_40px_var(--color-glow-soft)]' : 'bg-white/65'}`}
            >
              <h3 className="m-0">
                <button
                  type="button"
                  id={`${id}-q${i}`}
                  aria-expanded={isOpen}
                  aria-controls={`${id}-a${i}`}
                  onClick={() => setOpen(isOpen ? -1 : i)}
                  className="flex min-h-16 w-full cursor-pointer items-center gap-4 border-0 bg-transparent py-3.5 pr-[18px] pl-6 text-left text-[17px] font-bold text-ink"
                >
                  <span className="flex-1">{q}</span>
                  <span
                    aria-hidden="true"
                    className={`flex h-[34px] w-[34px] shrink-0 items-center justify-center rounded-full transition-[transform,background,color] duration-350 ease-soft ${isOpen ? 'rotate-45 bg-accent text-white' : 'bg-soft text-ink'}`}
                  >
                    <PlusIcon />
                  </span>
                </button>
              </h3>
              <div
                id={`${id}-a${i}`}
                role="region"
                aria-labelledby={`${id}-q${i}`}
                inert={!isOpen}
                className={`grid transition-[grid-template-rows,opacity] duration-400 ease-soft ${isOpen ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0'}`}
              >
                <div className="min-h-0 overflow-hidden">
                  <p className="m-0 px-6 pb-5 text-[15px] leading-[1.8] text-muted">{a}</p>
                </div>
              </div>
            </div>
          )
        })}
      </div>
    </section>
  )
}
