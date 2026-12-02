import type { LatestRelease } from './release'

// Set by vite.config.ts's define when the site is built: the latest release GitHub reported then, or null when there was none or GitHub could not be reached. The prerendered structured data takes the version and downloads from it, so publishing a release re-runs the website workflow (release.yml).
declare const __REEL_RELEASE__: LatestRelease | null

export const BUILD_RELEASE: LatestRelease | null = __REEL_RELEASE__
