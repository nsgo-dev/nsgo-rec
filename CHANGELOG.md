# Changelog

## Unreleased

- Record a dragged region, a whole display or a window to MP4 (H.264 or HEVC, 30 or 60 fps, pointer and click highlights optional) with ScreenCaptureKit, after an optional 3 or 5 second countdown; Rec's own windows stay out of the recording.
- The menu bar icon shows the countdown, the elapsed time and export progress; a click or the global shortcut (⇧⌘6 by default) starts and stops a recording, and its menu offers Restart, Cancel, the last recording closed unsaved, recent recordings and the default format.
- An editor opens after each recording: trim its start and end, save it as MP4 or as a GIF (10, 15 or 24 fps, 25 to 100% size) to `~/Movies/Rec` or a chosen folder, Save As, copy it, drag it out, or discard it with 5 seconds to undo.
- Settings for the shortcut, countdown, frame rate, codec, pointer, clicks, format, GIF options and save folder.
- A window guides the user to the Screen Recording permission and restarts Rec to apply it.
- The repository layout: the Rec app in `apps/rec`, built for macOS 15 and later on Apple silicon.
- Rec starts as a menu bar app with no Dock icon.
