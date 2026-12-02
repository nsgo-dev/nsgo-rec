import { createFileRoute, notFound } from '@tanstack/react-router'
import { Privacy } from '../../../components/Privacy'
import { privacyHead } from '../../../head'
import { isPageLang } from '../../../i18n'

// The privacy policy in every language but English, which is at /privacy/; vite.config.ts prerenders one per language. An unknown language segment is not found, as for the language pages.
export const Route = createFileRoute('/$lang/privacy/')({
  beforeLoad: ({ params }) => {
    if (!isPageLang(params.lang)) throw notFound()
  },
  head: ({ params }) => (isPageLang(params.lang) ? privacyHead(params.lang) : {}),
  component: LangPrivacy,
})

function LangPrivacy() {
  const { lang } = Route.useParams()
  return isPageLang(lang) ? <Privacy lang={lang} /> : null
}
