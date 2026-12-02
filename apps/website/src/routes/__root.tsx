import { QueryClientProvider } from '@tanstack/react-query'
import { HeadContent, Scripts, createRootRouteWithContext, useRouteContext, useRouterState } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { NotFound } from '../components/NotFound'
import { notFoundHead } from '../head'
import { LANGS, LANG_INFO, isPageLang } from '../i18n'
import type { RouterContext } from '../router'
import css from '../styles.css?url'

// The routes that take a /$lang/ segment: the language pages and their privacy policies.
const LANG_ROUTES: readonly string[] = ['/$lang/', '/$lang/privacy/']

// The root's head sees the matches typed for the root alone, hence the widened types.
function isUnknownLang(match: { routeId: string; params: object }) {
  const lang = (match.params as { lang?: string }).lang
  return LANG_ROUTES.includes(match.routeId) && lang !== undefined && !isPageLang(lang)
}

export const Route = createRootRouteWithContext<RouterContext>()({
  head: ({ matches }) => ({
    meta: [
      { charSet: 'utf-8' },
      { name: 'viewport', content: 'width=device-width, initial-scale=1' },
      { name: 'theme-color', content: '#F6FBFB' },
      // An unknown /$lang/ segment throws notFound before that route's head runs, so its 404 title and noindex come from here; otherwise this is the fallback title, which the page routes replace with their own.
      ...(matches.some(isUnknownLang) ? notFoundHead.meta : [{ title: 'Reel' }]),
    ],
    links: [
      { rel: 'stylesheet', href: css },
      { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' },
      { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' },
      { rel: 'manifest', href: '/site.webmanifest' },
    ],
  }),
  shellComponent: RootDocument,
  notFoundComponent: NotFound,
})

function RootDocument({ children }: { children: ReactNode }) {
  // The /$lang/ parameter of a language page or its privacy policy; the English root, /privacy/ and the 404 page are English.
  const langParam = useRouterState({ select: (s) => (s.matches.find((m) => LANG_ROUTES.includes(m.routeId))?.params as { lang?: string } | undefined)?.lang })
  const isHome = useRouterState({ select: (s) => s.matches.some((m) => m.routeId === '/') })
  const lang = langParam && isPageLang(langParam) ? langParam : 'en'
  const isLangPage = isHome || lang !== 'en'
  const { queryClient } = useRouteContext({ from: '__root__' })
  return (
    <html lang={LANG_INFO[lang].htmlLang}>
      <head>
        <HeadContent />
        {/* HeadContent keeps one meta tag per property, so the repeated og:locale:alternate tags are rendered here. */}
        {isLangPage && LANGS.filter((l) => l.code !== lang).map((l) => <meta key={l.code} property="og:locale:alternate" content={l.ogLocale} />)}
      </head>
      <body>
        <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
        <Scripts />
      </body>
    </html>
  )
}
