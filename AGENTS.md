# Reel

Reel is a lightweight screen recorder built with NSGo: pick a region, a window or a whole screen, record, trim, and save MP4 or GIF. Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code.

## Principles

- Keep each app under `apps/`: the Go code, `nsgo.yaml` and runtime payload of Reel in `apps/reel`; run Go and NSGo commands there.
- A website, when there is one, lives in `apps/website`, built with TanStack Start and Bun. Build web front ends with the TanStack stack, never Astro.
- Keep documentation at the repository root.
- macOS comes first. Keep platform code behind Go interfaces and build tags so Windows and Linux can be added without touching the UI.
- Use NSGo's `ui` components; put every user-visible word in `apps/reel/locales/` once the app has any.
- Report problems in NSGo itself to [nsgo-dev/nsgo](https://github.com/nsgo-dev/nsgo/issues), and link the issue from any workaround here.

## Verification

From `apps/reel`, run `go vet ./...`, `GOOS=windows go vet ./...` and `GOOS=linux go vet ./...` (platform code must stay behind build tags) and `go tool nsgo test ./...`. CI runs the same vet and tests on macOS, Windows and Linux, so a test that only holds on one platform needs its own build tag or skip. The headless tests drive the tray, overlay panels and editor on nsgotest's fake displays, which a `-target` run does not model, so they skip there. A green headless run does not prove native behavior: on a Mac whose terminal has Screen Recording permission, run `go test -tags integration ./recorder/ ./media/ ./internal/objcx/` for the real capture, trim and GIF path, and review UI changes in a real window.

## Website

`apps/website` is a TanStack Start site prerendered to static HTML; run `bun install`, then `bun run dev` to work on it and `bun run build` and `bun run typecheck` to check it (the build writes `dist/client` and fails when a route does not prerender). Put every word in `src/i18n/`, one file per language typed by `Dict` in `dict.ts` so a missing string fails the typecheck, with the language list (paths, `lang` tags, Open Graph locales) in `langs.ts`, use the theme tokens in `src/styles.css`, and keep its copy true to what Reel does today, marking planned work as coming soon. Check layout at 1440 and 390 pixels wide. CI builds it on pull requests and publishes it to GitHub Pages from `main` (`.github/workflows/website.yml`).

## Chrome extension

`apps/chrome` is Reel for Chrome, a Manifest V3 extension (see ARCHITECTURE.md). From there run `bun install`, then `bun run typecheck`, `bun run test`, `bun run build`, `bun run zip` and `bun run e2e`, which loads the zip into Playwright's Chrome for Testing (`bunx playwright install chromium`) and checks every page in all 16 languages for clipped words, unnamed controls and the keyboard; CI runs the same (`.github/workflows/chrome.yml`), and `bun run store` for the store's images. A change to the release wiring (`release.yml` calls `chrome.yml`) or its scripts also runs `tools/test.sh` and `shellcheck tools/*.sh` from the repository root. Put the extension's own words in `locales/en.yaml` and every other `locales/<lang>.yaml` (a missing key fails the build), and list a word the desktop app already has in `shared-keys.txt` instead of copying it; use the tokens in `src/ui/tokens.css`, which must match `apps/reel/ui/theme.go`. Keep the manifest's permissions to the list ARCHITECTURE.md settles, and `store/listing.md` in step with them. Reel for Chrome releases with the desktop app from the same `v<version>` tag and carries the same version, so a release bumps `apps/chrome/package.json` with `apps/reel/nsgo.yaml`; Chrome changes go in `CHANGELOG.md` under `## Unreleased` with the desktop app's, and those notes also reach the desktop app's update prompt, so the section's first line has to make sense to a desktop user. Never tag or upload to the store from an agent session.

## Documentation

- Update a document only when a fact its reader needs changes, and repair what you touch instead of appending to it.
- Record user-visible changes in [CHANGELOG.md](CHANGELOG.md).
- Keep `README.md` and `README.zh-CN.md` equivalent; everything else, including code comments, is English.
