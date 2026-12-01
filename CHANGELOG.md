# Changelog

## Unreleased

- Renamed to Reel: the app is Reel (bundle id `dev.nsgo.reel`, so its settings and Screen Recording permission start fresh), it saves to `~/Movies/Reel`, the repository is nsgo-dev/nsgo-reel with the app in `apps/reel`, and the site is reel.nsgo.dev.
- The website at reel.nsgo.dev, in English and Simplified Chinese: what Reel does today, what is coming (auto-zoom, Windows, Linux), the latest release for download with GitHub Releases as the fallback, and the FAQ. It is built from `apps/website` and published to GitHub Pages.
- Record a region, a whole display or a window to MP4 (H.264 or HEVC, 30 or 60 fps, pointer and click highlights optional) with ScreenCaptureKit; Reel's own windows and panels stay out of the recording.
- A click on the menu bar icon opens a quick panel under it: Start Recording with its shortcut, the mode (Screen, Window or Region, remembered), the last three recordings with their length and age, which a click shows in Finder and a button copies, the save folder, Settings and Quit. Its menu offers Record Region, Screen or Window and the last recording closed unsaved, and Stop, Restart, Discard and Cancel while recording.
- The selection overlay dims every display but the target, with a hint bar at the top that says what to do and offers Cancel (Esc). Drag a region, drag inside it to move it or drag its corners to resize it, with its size in pixels and rule-of-thirds lines; a toolbar under it picks a Free, 16:9, 9:16, 1:1 or 4:3 aspect, toggles the countdown and the pointer, and records. Choosing a window highlights the one under the pointer with its app and size, and a click records it.
- An optional 3 or 5 second countdown shows a ring around the seconds left, with Start now (Space) and Cancel (Esc).
- While recording, a floating bar on the recorded display shows the elapsed time with Stop, Restart and Discard, which Undo brings back into the editor within 6 seconds; it collapses to a small capsule and docks at the top or bottom when dragged by its grip. A dashed frame with red corners marks what is recorded, for a region, a window (following it as it moves) or a whole display, and the menu bar icon shows the countdown, the elapsed time and export progress.
- The processing panel opens after each recording: name it, preview it, trim its start and end on the timeline, and save it as MP4 or as a GIF (10, 15 or 24 fps, 25 to 100% size) to `~/Movies/Reel` or a chosen folder, Save As, copy it, drag it out, or discard it with 6 seconds to undo. A name already taken gets " 2", " 3" and so on, as Finder numbers copies.
- Settings in grouped cards for the frame rate, countdown, codec, pointer, clicks, shortcut, save folder, format and GIF options.
- A three-step onboarding on first launch: a welcome, the Screen Recording permission (it opens System Settings, waits for the switch and restarts Reel when macOS needs it), and the shortcut, after which Finish and record starts a selection. Without the permission, recording opens the same step.
- The global shortcut is ⌥⇧R on new installs (change it in Settings).
- A new app icon and a menu bar icon drawn from Reel's mark, its dot red while recording.
- The repository layout: the Reel app in `apps/reel`, built for macOS 15 and later on Apple silicon.
- Reel starts as a menu bar app with no Dock icon.
- Groundwork for Windows and Linux: the recorder reports what the platform can capture, and Reel is vetted and tested on macOS, Windows and Linux.
- Groundwork for zoom (#3): exports apply zoom segments. An MP4 whose kept range a segment shows in is re-encoded in its own codec at the recording's frame rate, trimmed and zoomed in one pass, with a progress bar and Cancel; a GIF follows the zoom frame by frame at full detail. An MP4 without zoom in its range is still cut without re-encoding.
- Groundwork for auto-zoom on macOS: each recording keeps where the pointer moved and clicked, aligned to the movie and following a recorded window as it moves, in a small file beside it that discarding the recording deletes, and ⌥⇧Z marks a zoom on the pointer while recording (the shortcut is held only during a recording). The editor does not use them yet.
