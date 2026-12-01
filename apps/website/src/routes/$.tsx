import { createFileRoute } from '@tanstack/react-router'
import { NotFound } from '../components/NotFound'

// Catch-all route. The build prerenders it at /404 into 404.html, which GitHub Pages serves for every unknown path; there the browser matches this same route, so hydration lines up.
export const Route = createFileRoute('/$')({
  head: () => ({ meta: [{ title: 'Page not found · Reel' }, { name: 'robots', content: 'noindex' }] }),
  component: NotFound,
})
