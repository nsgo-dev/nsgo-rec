import { queryOptions, useQuery } from '@tanstack/react-query'

const LATEST_RELEASE_API = 'https://api.github.com/repos/nsgo-dev/reel-app/releases/latest'

interface GitHubAsset {
  name: string
  browser_download_url: string
}

interface GitHubRelease {
  tag_name: string
  html_url: string
  published_at: string
  assets: GitHubAsset[]
}

export interface ReleaseAsset {
  name: string
  url: string
}

// The installers the release workflow attaches, named reel-<version>-<target>; each is null when the release lacks it.
export interface ReleaseAssets {
  mac: ReleaseAsset | null
  windows: ReleaseAsset | null
  deb: ReleaseAsset | null
  arch: ReleaseAsset | null
  appImage: ReleaseAsset | null
}

export interface LatestRelease {
  version: string
  pageUrl: string
  // ISO 8601 time GitHub published the release.
  publishedAt: string
  assets: ReleaseAssets
  // Reel for Chrome's zip, reel-chrome-<version>.zip, which releases carry beside the installers from 0.2.0 on; null when the release lacks it. Kept out of assets, the desktop app's downloads.
  chromeZip: ReleaseAsset | null
}

const PATTERNS: Record<keyof ReleaseAssets, RegExp> = {
  mac: /-macos-arm64\.dmg$/i,
  windows: /-windows-x64-setup\.exe$/i,
  deb: /-linux-x64\.deb$/i,
  arch: /-linux-x64\.pkg\.tar\.(gz|zst)$/i,
  appImage: /-linux-x64\.AppImage$/i,
}

const CHROME_ZIP = /^reel-chrome-[0-9.]+\.zip$/i

function pickOne(assets: GitHubAsset[], pattern: RegExp): ReleaseAsset | null {
  const a = assets.find((asset) => pattern.test(asset.name))
  return a ? { name: a.name, url: a.browser_download_url } : null
}

function pickAssets(assets: GitHubAsset[]): ReleaseAssets {
  const pick = (pattern: RegExp) => pickOne(assets, pattern)
  return { mac: pick(PATTERNS.mac), windows: pick(PATTERNS.windows), deb: pick(PATTERNS.deb), arch: pick(PATTERNS.arch), appImage: pick(PATTERNS.appImage) }
}

// GitHub answers 404 while the repository has no release; that is a normal state, not an error. The build passes a token (vite.config.ts) so CI runners sharing an IP stay under the anonymous rate limit; the browser never does.
export async function fetchLatestRelease(token?: string): Promise<LatestRelease | null> {
  const headers: Record<string, string> = { Accept: 'application/vnd.github+json' }
  if (token) headers.Authorization = `Bearer ${token}`
  const res = await fetch(LATEST_RELEASE_API, { headers })
  if (res.status === 404) return null
  if (!res.ok) throw new Error(`GitHub releases: ${res.status}`)
  const release = (await res.json()) as GitHubRelease
  return { version: release.tag_name, pageUrl: release.html_url, publishedAt: release.published_at, assets: pickAssets(release.assets), chromeZip: pickOne(release.assets, CHROME_ZIP) }
}

export const latestReleaseQuery = queryOptions({
  queryKey: ['github', 'reel-app', 'latest-release'],
  queryFn: () => fetchLatestRelease(),
  staleTime: 10 * 60 * 1000,
  retry: 1,
})

// The query only runs in the browser: the prerendered HTML shows the Releases fallback until it resolves.
export function useLatestRelease() {
  return useQuery(latestReleaseQuery)
}
