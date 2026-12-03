# Reel

**English** | [简体中文](README.zh-CN.md)

A lightweight screen recorder built with [NSGo](https://github.com/nsgo-dev/nsgo): pick a region, a window or a whole screen, record, trim, and save as MP4 or GIF.

Website: [reel.nsgo.dev](https://reel.nsgo.dev)

It sits between the macOS screenshot toolbar, which only saves `.mov` and hides where the file went, and OBS, which is built for streaming. macOS comes first; Windows and Linux follow.

## Screenshots

<p align="center">
  <img src="apps/website/public/shots/tray-panel-default.png" alt="Reel menu bar panel" width="260">
  <img src="apps/website/public/shots/hud-bar-bottom.png" alt="Reel recording controls" width="520">
</p>
<p align="center">
  <img src="apps/website/public/shots/editor-default.png" alt="Reel trim and export panel" width="720">
</p>

The menu bar panel starts a screen, window or region recording and keeps recent captures close at hand. The floating bar stays out of the way while recording, and the editor trims the result before exporting it as MP4 or GIF.

## Features

- Records a region you drag, a whole display or a single window to MP4 (H.264, or HEVC where the Mac has it), at 30 or 60 fps, with or without the pointer and click highlights.
- Lives in the menu bar: a click opens a quick panel to start a recording of the screen, a window or a region, with your last three recordings to show in Finder or copy. The icon shows the countdown and the elapsed time.
- Pick a region with an aspect ratio (free, 16:9, 9:16, 1:1 or 4:3), move and resize it, or click the window to record; a hint bar says what to do and offers Cancel.
- While recording, a floating bar shows the time and stops, restarts or discards the recording (with Undo); collapse it to a capsule or drag it to the top of the screen.
- A processing panel opens when you stop: name the recording, trim the start and end, then save as MP4 or as a GIF at 10, 15 or 24 fps and 100, 75, 50 or 25% of the size. Save puts the file in `~/Movies/Reel` (or the folder you choose) and shows it in Finder, numbering a taken name " 2", " 3"; you can also Save As, copy the file, or drag it out.
- Zoom: the panel zooms in where you clicked while recording (Auto-zoom on clicks, on by default), and a zoom track under the timeline shows each zoom, which you can select, resize by its edges, set to 1.25×, 1.5× or 2×, remove, or add at the playhead. Press ⌥⇧Z while recording to mark a zoom on the pointer; the floating bar flashes a zoom icon to confirm it. The preview plays the zoom and the saved MP4 or GIF follows it. Clicks and marks are recorded on macOS; on Windows and Linux they come with those ports, and zooms can be added by hand.
- Remembers the last region and the last mode.
- Speaks 16 languages: English, Simplified and Traditional Chinese, Japanese, Korean, Spanish, Brazilian Portuguese, French, German, Russian, Italian, Turkish, Indonesian, Vietnamese, Thai and Polish. It follows the system's language, or the one you choose in Settings › Language.

## Requirements

- macOS 15 or later on Apple silicon.
- The Screen Recording permission. The onboarding on first launch takes you to System Settings; macOS applies the permission after Reel restarts, which the onboarding does for you.

Windows and Linux builds are released for x64. Windows needs Windows 10 version 2004 or later, and keeps Reel's windows out of recordings as macOS does. On Linux (a .deb, an Arch package or an AppImage) Reel records through the desktop's ScreenCast portal and PipeWire, or through the X server on an X11 session without the portal; Reel's own windows can be recorded there, so it shows no control bar while recording (stop from the tray icon or the shortcut), and under Wayland the system's ScreenCast picker chooses the screen or window, and a region is dragged on a frozen picture of the screen. The Linux preview needs GStreamer's H.264 decoder (gst-libav). Both builds encode with the FFmpeg libraries they ship under the LGPL 2.1, through a hardware encoder where one opens and otherwise in software (OpenH264 for H.264 on Linux); Settings › Acknowledgements and [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES) say where their source is.

## Shortcuts

| Where | Key | What it does |
| --- | --- | --- |
| Anywhere | ⌥⇧R (change it in Settings; Alt+Shift+R on Windows and Linux) | Start selecting a region; stop the recording |
| Recording | ⌥⇧Z (change it in Settings; Alt+Shift+Z on Windows and Linux) | Mark a zoom on the pointer |
| Selection | Drag | Select a region; drag inside it to move it, drag a corner to resize it; hold Shift to keep its shape |
| Selection | Click a window / Space | Select that window / the whole display |
| Selection | Arrow keys, Shift-arrow keys | Move the region by 1 or 10 points |
| Selection | Return / Esc | Record / cancel |
| Countdown | Space / Esc | Start now / cancel |
| Processing panel | Return or ⌘S, ⇧⌘S | Save, Save As |
| Processing panel | ⌘C | Copy the file |
| Processing panel | Space | Play or pause the preview |
| Processing panel | Z | Select the zoom at the playhead, or add one there |
| Processing panel | 1 / 2 / 3, Delete | Set the selected zoom to 1.25×, 1.5× or 2×; remove it (⌘Z brings it back) |
| Processing panel | Esc | Unselect the zoom selected |
| Processing panel | Esc, then ⌘Z | Discard, then bring the recording back within 6 seconds |

## Build and run

Requires Go 1.27.4 or later on macOS. Run every command from `apps/reel`.

```sh
cd apps/reel
go tool nsgo build .   # builds dist/Reel-<version>-macos_arm64/Reel.app
go tool nsgo test ./...
```

Open the built `Reel.app` to record: ScreenCaptureKit lists only apps started from their bundle, so `go tool nsgo dev .` runs the interface but cannot record. macOS ties the Screen Recording permission to the app's signature; with the default ad-hoc signature each build asks for it again, so set `sign.identity` in `nsgo.yaml` to an Apple Development certificate when you work on recording.

The tests that record the real screen need a display and the Screen Recording permission for your terminal:

```sh
go test -tags integration ./recorder/ ./media/
```

## Reel for Chrome

`apps/chrome` is Reel for Chrome, a Chrome extension (Chrome 116 or later) that records the current tab, a window or the screen, with the tab's or system's sound and the microphone, trims the recording and saves it as WebM, MP4 or GIF, in the same 16 languages; its settings page sets the countdown, the sound, the quality, the format and GIF options and the language. Its page on the Chrome Web Store is coming; until then, download `reel-chrome-<version>.zip` from the [latest release](https://github.com/nsgo-dev/reel-app/releases/latest), unzip it and load the folder at `chrome://extensions` with Developer mode on. Each release carries the extension beside the desktop app, with the same version. To build it yourself with [Bun](https://bun.sh), load `dist/extension` instead:

```sh
cd apps/chrome
bun install
bun run build   # dist/extension
```

What it keeps and what it sends (nothing) is in the [privacy policy](https://reel.nsgo.dev/privacy/).

## Website

The site at [reel.nsgo.dev](https://reel.nsgo.dev) lives in `apps/website` (TanStack Start, prerendered to static HTML and published to GitHub Pages from `main`). It needs [Bun](https://bun.sh):

```sh
cd apps/website
bun install
bun run dev     # http://localhost:3000
bun run build   # static site in dist/client
```

## License

[Apache-2.0](LICENSE)
