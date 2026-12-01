import { createFileRoute } from '@tanstack/react-router'
import { Page } from '../../components/Page'
import { pageHead } from '../../head'

export const Route = createFileRoute('/zh/')({
  head: () => pageHead('zh'),
  component: () => <Page lang="zh" />,
})
