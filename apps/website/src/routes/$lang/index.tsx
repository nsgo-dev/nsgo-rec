import { createFileRoute, notFound } from '@tanstack/react-router'
import { Page } from '../../components/Page'
import { pageHead } from '../../head'
import { isPageLang } from '../../i18n'

// Every language but English, which lives at the root: /zh/, /ja/, /pt-br/, ... vite.config.ts prerenders one page per language. Any other single segment (/xx/) is not found: the root route renders the 404 page and its head (see __root.tsx).
export const Route = createFileRoute('/$lang/')({
  beforeLoad: ({ params }) => {
    if (!isPageLang(params.lang)) throw notFound()
  },
  head: ({ params }) => (isPageLang(params.lang) ? pageHead(params.lang) : {}),
  component: LangPage,
})

function LangPage() {
  const { lang } = Route.useParams()
  return isPageLang(lang) ? <Page lang={lang} /> : null
}
