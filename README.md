# Rec

**English** | [简体中文](README.zh-CN.md)

A lightweight screen recorder built with [NSGo](https://github.com/nsgo-dev/nsgo): pick a region, a window or a whole screen, record, trim, and save as MP4 or GIF.

It sits between the macOS screenshot toolbar, which only saves `.mov` and hides where the file went, and OBS, which is built for streaming. macOS comes first; Windows and Linux follow.

## Features

- Records a region you drag, a whole display or a single window to MP4 (H.264, or HEVC where the Mac has it), at 30 or 60 fps, with or without the pointer and click highlights.
- Lives in the menu bar: the icon shows the countdown and the elapsed time, and a click stops the recording.
- An editor opens when you stop: trim the start and end, then save as MP4 or as a GIF at 10, 15 or 24 fps and 100, 75, 50 or 25% of the size. Save puts the file in `~/Movies/Rec` (or the folder you choose) and shows it in Finder; you can also Save As, copy the file, or drag it out of the editor.
- Remembers the last region, and lists recent recordings in the menu.

## Requirements

- macOS 15 or later on Apple silicon.
- The Screen Recording permission. The first recording opens a window that takes you to System Settings; macOS applies the permission after Rec restarts, which the same window does for you.

## Shortcuts

| Where | Key | What it does |
| --- | --- | --- |
| Anywhere | ⇧⌘6 (change it in Settings) | Start selecting a region; stop the recording |
| Selection | Drag | Select a region; hold Shift to keep its shape |
| Selection | Click a window / Space | Select that window / the whole display |
| Selection | Arrow keys, Shift-arrow keys | Move the region by 1 or 10 points |
| Selection | Return / Esc | Record / cancel |
| Editor | Return or ⌘S, ⇧⌘S | Save, Save As |
| Editor | ⌘C | Copy the file |
| Editor | Space | Play or pause the preview |
| Editor | Esc, then ⌘Z | Discard, then bring the recording back within 5 seconds |

## Build and run

Requires Go 1.27.4 or later on macOS. Run every command from `apps/rec`.

```sh
cd apps/rec
go tool nsgo build .   # builds dist/Rec-<version>-macos_arm64/Rec.app
go tool nsgo test ./...
```

Open the built `Rec.app` to record: ScreenCaptureKit lists only apps started from their bundle, so `go tool nsgo dev .` runs the interface but cannot record. macOS ties the Screen Recording permission to the app's signature; with the default ad-hoc signature each build asks for it again, so set `sign.identity` in `nsgo.yaml` to an Apple Development certificate when you work on recording.

The tests that record the real screen need a display and the Screen Recording permission for your terminal:

```sh
go test -tags integration ./recorder/ ./media/
```

## License

[Apache-2.0](LICENSE)
