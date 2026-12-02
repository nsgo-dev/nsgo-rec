import { DICTS, type Lang } from '../i18n'
import { Cta } from './Cta'
import { Download } from './Download'
import { Faq } from './Faq'
import { Chips, Features } from './Features'
import { Footer } from './Footer'
import { Hero } from './Hero'
import { HowItWorks } from './HowItWorks'
import { LangHint } from './LangHint'
import { Nav } from './Nav'
import { Scenes } from './Scenes'

export function Page({ lang }: { lang: Lang }) {
  const t = DICTS[lang]
  return (
    <div className="min-h-screen overflow-x-clip bg-bg text-ink">
      <Nav t={t} lang={lang} />
      <LangHint lang={lang} />
      <main>
        <Hero t={t} />
        <Chips t={t} />
        <Features t={t} />
        <HowItWorks t={t} />
        <Scenes t={t} />
        <Download t={t} lang={lang} />
        <Faq t={t} />
        <Cta t={t} />
      </main>
      <Footer t={t} lang={lang} />
    </div>
  )
}
