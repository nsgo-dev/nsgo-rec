import { queryOptions, useQuery } from '@tanstack/react-query'

const LATEST_RELEASE_API = 'https://api.github.com/repos/nsgo-dev/nsgo-reel/releases/latest'

interface GitHubAsset {
  name: string
  browser_download_url: string
}

interface GitHubRelease {
  tag_name: string
  html_url: string
  assets: GitHubAsset[]
}

export interface LatestRelease {
  version: string
  pageUrl: string
  macAsset: { name: string; url: string } | null
}

// Prefer a disk image, then a zipped app; a name that says it is for another platform is skipped.
function pickMacAsset(assets: GitHubAsset[]): GitHubAsset | undefined {
  const forMac = assets.filter((a) => !/windows|win64|linux|\.exe$|\.msi$|\.deb$|\.rpm$|\.appimage$/i.test(a.name))
  return forMac.find((a) => /\.dmg$/i.test(a.name)) ?? forMac.find((a) => /\.zip$/i.test(a.name) && /mac|darwin|arm64|reel/i.test(a.name))
}

// GitHub answers 404 while the repository has no release; that is a normal state, not an error.
async function fetchLatestRelease(): Promise<LatestRelease | null> {
  const res = await fetch(LATEST_RELEASE_API, { headers: { Accept: 'application/vnd.github+json' } })
  if (res.status === 404) return null
  if (!res.ok) throw new Error(`GitHub releases: ${res.status}`)
  const release = (await res.json()) as GitHubRelease
  const asset = pickMacAsset(release.assets)
  return {
    version: release.tag_name,
    pageUrl: release.html_url,
    macAsset: asset ? { name: asset.name, url: asset.browser_download_url } : null,
  }
}

export const latestReleaseQuery = queryOptions({
  queryKey: ['github', 'nsgo-reel', 'latest-release'],
  queryFn: fetchLatestRelease,
  staleTime: 10 * 60 * 1000,
  retry: 1,
})

// The query only runs in the browser: the prerendered HTML shows the Releases fallback until it resolves.
export function useLatestRelease() {
  return useQuery(latestReleaseQuery)
}
