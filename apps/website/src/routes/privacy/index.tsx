import { createFileRoute } from '@tanstack/react-router'
import { Privacy } from '../../components/Privacy'
import { privacyHead } from '../../head'

export const Route = createFileRoute('/privacy/')({
  head: () => privacyHead('en'),
  component: () => <Privacy lang="en" />,
})
