import { createFileRoute } from '@tanstack/react-router'
import { Page } from '../components/Page'
import { pageHead } from '../head'

export const Route = createFileRoute('/')({
  head: () => pageHead('en'),
  component: () => <Page lang="en" />,
})
