# M0 spike findings

Measured on 2026-12-01 on macOS 27.2.1 (build 26B131), Apple Silicon (arm64), MacBook Pro built-in display 1512×982 pt at 2x plus an external 1920×1080 pt display at 2x placed above it (NSGo frame origin -221,-1080). Go 1.27.4, NSGo `v0.4.1-0.20261201010844-13b8f6bc98ba`, purego v0.11.3. No cgo.

Screen Recording was already granted to the terminal (cmux) that launched every probe, so `CGPreflightScreenCaptureAccess` returned true and `CGRequestScreenCaptureAccess` was never called. Accessibility was also granted, which allowed one synthetic click and one pointer move per run.

## Verdict

Every M0 question has a workable answer and none needs an upstream change before v1. Gap 1 (exact-frame overlay) does not block v1: `Show()` followed by `SetWindowFrame(display.Frame)` in the same `Post` puts each panel over the whole display, above the menu bar and the Dock, with no misplaced frame. The remaining upstream items are conveniences (see the last section).

## Probes

All code is under `apps/rec/spike/` and builds with plain `go build`; outputs, logs, CSVs and PNGs go to `apps/rec/spike/out/` (ignored by git).

- `objcx/`: the GC-safe block bridge, copied from NSGo's `internal/platform/objcblock` with its Apache-2.0 header (purego v0.11.3's `objc.NewBlock` converts a Go stack address to `uintptr` before `_Block_copy`, see NSGo `docs/architecture/layers.md` line 207; tracked upstream in nsgo-dev/nsgo#2828), plus small helpers (frameworks, NSString, autorelease pool, thread/queue description).
- `sck/`: SCShareableContent, SCContentFilter, SCStreamConfiguration, SCStream with only an SCRecordingOutput, delegate classes registered once with `objc.RegisterClass`.
- `av/`: AVAssetWriter (synthetic MP4 whose frames encode their index as 16 black/white blocks), AVAssetExportSession, AVAssetReader (BGRA and compressed samples).
- `cmd/sckprobe`: b, c, d from a plain process.
- `cmd/overlay`: a, h and the click check inside a real NSGo accessory app (`nsgo.Run(App, nsgo.HideDock())`), run from a minimal ad hoc signed bundle `RecSpike.app` (bundle id `dev.nsgo.rec.spike`) so SCK sees a bundled app. It records the main display three ways at once (no filter; excluding this app with `showMouseClicks` on; excluding this app with it off), shows one panel per display for about 2 s, and quits by itself. `SPIKE_ORDER=frame-then-show`, `SPIKE_DOCK=1` and `SPIKE_FULLSCREEN=1` select the variants below.
- `cmd/avprobe`: e and f. `cmd/framegrab`: writes one decoded frame as PNG. `cmd/moviesprobe`: g, launched with `open` as its own app. `perm`: step 0.

## a) One transparent panel per display

Setup: `desktop.OpenPanel(app, PanelOptions{Width, Height: display size, Transparent: true})` per `desktop.Monitors` entry; the content is a view with a 50% magenta fill and a 24 pt opaque magenta border. In one `app.Post`: `win.Show()` then `desktop.SetWindowFrame(panelScope, WindowFrame{X, Y, Width, Height: display.Frame, Move: true})`.

- Placement: AppKit reports `NsgoPanel` frames exactly equal to each `NSScreen.frame` (`{0,0,1512,982}` and `{-221,982,1920,1080}`), level 25, collectionBehavior `0x101` (canJoinAllSpaces | fullScreenAuxiliary). SCK lists both windows at layer 25 with the display frames. AppKit did not constrain the borderless panel.
- Menu bar: covered. The system `Menubar` window is layer 24; in the unfiltered recording the top 24 pt band is magenta over the menu bar. The band measured 83% magenta only because a third-party window at layer 27 (a notch "island" helper) draws above level 25. Anything at a level above 25 will draw over the overlay.
- Dock: covered. The Dock auto-hides on this Mac, so the probe held the pointer on the bottom edge to reveal it. The excluded recording shows the revealed Dock; the unfiltered recording at the same moment shows the Dock under the 50% tint with the opaque bottom band over it (bottom band 99.9–100% magenta). Evidence: `out/dock-excluded.png`, `out/dock-full.png`.
- Full-screen Space: partially verified. NSGo's own window cannot enter full screen in an accessory app (see NSGo issues), so the probe gave its probe window `NSWindowCollectionBehaviorFullScreenPrimary` itself and toggled full screen. The display then showed a full-screen Space (no menu bar, a full-screen window from the top edge) and the panel covered it: whole-frame magenta 99%, all four bands 100% except the top band at 83% (the same layer-27 window). The frames that prove it showed another app's private content and were deleted after measuring; only the numbers are kept in `out/overlay-fullscreen.log`.
- Flash: none with `Show()` then `SetWindowFrame`. In the 60 fps unfiltered recording the first frame in which the panel appears already covers the whole display (whole-frame coverage 95%); over the next ~3 frames (≈50 ms) the edge bands rise evenly on all sides (top 0.41→0.69→0.83, left 0.33→0.49→0.66), which is AppKit's order-in fade, not a geometry jump. Hiding takes about two frames: coverage went 1.00 → 0.66 → 0.00 within ~25 ms.
- The other order is worse: `SetWindowFrame` before `Show()` loses the frame, because `Show` of a panel with no anchor re-places it at its default spot clamped into `visibleFrame` with 8 pt insets (`internal/platform/macos/app.go:280-338`). The re-applied frame then lands a few frames later; the recording shows ~5 frames with asymmetric edge coverage (right band 97% while left is 49%), i.e. a visible 8 pt shift. Always call `Show()` first.
- Content scope: the panel's content function ran at `OpenPanel` time, so the panel's `*core.Scope` was available before the first `Show()`.

## b) SCStream with only SCRecordingOutput

- Works on macOS 27 with no SCStreamOutput attached. A 3 s recording of the main display (3024×1964 px, `minimumFrameInterval` 1/60 read back as 0.01667 s) produced a valid MP4: 1.82–2.58 MB, duration 3.06 s, 120–133 samples. A 480×270 pt `sourceRect` recording at 960×540 px: 243–317 KB, 3.05 s.
- Output is variable frame rate: SCK only emits changed frames, so the nominal rate was 15–42 fps under a 60 fps cap. Keyframes came every ~1.4–2.1 s. `availableVideoCodecTypes` = `[avc1 hvc1]`, `availableOutputFileTypes` = `[public.mpeg-4 com.apple.quicktime-movie]`.
- `recordedDuration` advances in whole seconds (0, 1, 2, 3 while polled every 0.5 s); `recordedFileSize` grows continuously. Good enough for the tray's `mm:ss`.
- Callback order: `startCapture` completion, then `recordingOutputDidStartRecording:`; on stop, `stopCapture` completion then `recordingOutputDidFinishRecording:` ~40 ms later. The file is complete after the finish callback.
- Our accessory app is listed in `SCShareableContent.applications`, with its bundle id and name, before it shows any window and while panels show. A plain unbundled CLI process with no windows is not listed, so the real app must always run from its bundle.
- `showMouseClicks` works, including when our app is excluded: after a synthetic click the click region changed by 17–22 (mean brightness, 0–765 scale) with it on and 0.9–3.4 with it off, and the frame shows the ring around the cursor (`out/overlay-excluded-click-ring.png`). `showMouseClicks` reads back true after setting it; the stream used BGRA.

## c) sourceRect coordinates

Display-local points with a top-left origin. Proof: a full-display recording and a `sourceRect = {200,120,480,270}` recording ran at the same time; the region frame was compared with crops of the full frame under four hypotheses. Mean |Δluma|: top-left/points 0.35, bottom-left/points 14.57, top-left/pixels 17.77, bottom-left/pixels 16.16 (region content luma range 15–215). Output size is set separately with `width`/`height` in pixels. The external display with a negative origin was not recorded; `sourceRect` is per display, so `geom` converts NSGo global points to display-local points before setting it.

## d) Threads and the block bridge

No callback arrived on the main thread. Observed queues:

| Callback | Queue |
|---|---|
| `getShareableContentWithCompletionHandler:` | `com.apple.NSXPCConnection.m-user.com.apple.replayd` (300 of 300) |
| `startCaptureWithCompletionHandler:`, `stopCaptureWithCompletionHandler:` | `com.screenCaptureKit.streamQueue` |
| `recordingOutputDidStartRecording:`, `recordingOutputDidFinishRecording:` | `com.apple.NSXPCConnection.m-user.com.apple.replayd` |
| `exportAsynchronouslyWithCompletionHandler:` | `com.apple.coremedia.figassetexportsession.notifications` |
| `finishWritingWithCompletionHandler:` | `com.apple.root.default-qos` |

Stress with four goroutines allocating and recursing (to move stacks) and `runtime.GC()` every 50 calls: 300 `getShareableContent` round trips and 5,000 `dispatch_async` blocks (half on a serial queue, half on a global queue) each capturing a heap buffer. No crash, the checksum matched (12497500), and live blocks went from 0 back to 0, so every block's dispose ran. purego's own `objc.NewBlock` was not used.

`core.Scope.Post` runs on NSGo's graph goroutine, which was a GCD worker thread here, not the main thread. App code that must call AppKit has to hop to the main queue itself; `dispatch_async(&_dispatch_main_q, block)` with the bridge above ran on the main thread as expected.

## e) Passthrough trim

Frame-exact in presentation. Synthetic 650×360, 30 fps, 120 frames, keyframe at most every 30 frames (H.264 with reordering): a passthrough export with `timeRange` [1.5 s, 3.2 s) gave duration 1.7000 s exactly, and decoding it with AVAssetReader yields 51 frames whose encoded indices are 45..95, exactly the requested frames, with PTS 0.0000..1.6667. A real SCK recording cut [0.8 s, 2.3 s) also came out at exactly 1.5000 s.

It is exact through the edit list, not by re-encoding: the file keeps the GOP before the cut (61 compressed samples for 51 shown frames; 58 for 44 in the SCK cut), and AVFoundation hides the extra frames. Players that ignore MP4 edit lists would show up to one GOP (~1.4–2.1 s for SCK output) of extra lead-in. `AVAssetExportPresetHighestQuality` with the same range produced a byte-identical file, so that preset is not a way to force a re-encode on this system; if a re-encode is ever needed it has to be AVAssetReader plus AVAssetWriter.

## f) AVAssetReader BGRA

Works. Output pixel format is `0x42475241` (`kCVPixelFormatType_32BGRA`); all 120 synthetic frames and all frames of the SCK recordings decoded. Row padding exists: a 650 px wide video has `bytesPerRow` 2624 instead of 2600 (24 bytes per row), so frames must be copied row by row. SCK recordings at 960 and 3024 px had no padding.

## g) Writing to ~/Movies

No prompt. `MoviesProbe.app` (its own bundle id, launched with `open`, so it is its own responsible process) created `~/Movies/nsgo-rec-spike/`, wrote 1 MiB, renamed it, listed and read it back in under 2 ms with no error. The only TCC log entry for it in that window was syspolicyd's `kTCCServiceDeveloperTool` launch check; there was no file-access service request. The folder was deleted afterwards.

## h) Excluding our own panels

Works. With `initWithDisplay:excludingApplications:@[our SCRunningApplication]:exceptingWindows:@[]`, created before the panels existed, both excluded recordings contain no magenta at all (0.00 in every band and over the whole frame, in all four runs), while the unfiltered recording made at the same time is 98% magenta. Panels opened after the stream started are excluded too, so the overlay and the recording border do not need to hide before recording.

## Changes to the design

- Section 2 and T4: show each overlay panel, then call `SetWindowFrame(display.Frame)` from the panel's scope in the same `Post`; never set the frame first. Expect a ~50 ms AppKit fade-in on show and hide.
- Section 15 risk 1 (gap 1) is retired for v1: no upstream PR is needed before v1. `PanelOptions.Frame` remains a nice-to-have.
- Section 15 risk 3 is retired: the accessory app is listed in shareable content and app exclusion removes all our panels, including ones opened after capture starts; the click ring is still recorded.
- Section 4 step 4: `sourceRect` is display-local points with a top-left origin (verified); set `width`/`height` in pixels separately.
- Section 4: SCK delegate callbacks and completions arrive on SCK's XPC and stream queues, never on main; route them through `Scope.Post`. `Scope.Post` itself is not the main thread, so the few AppKit calls the app makes itself must dispatch to the main queue.
- Section 4 block lifecycle and `internal/objcx`: use the copied NSGo objcblock bridge (`spike/objcx/block_darwin.go`), not purego's `objc.NewBlock`; it survived the stress run.
- Section 5: drop the planned re-encode fallback. Passthrough with `timeRange` is frame-exact via an edit list; the trimmed file carries up to one extra GOP that edit-list-ignoring players would show. `HighestQuality` does not force a re-encode.
- Sections 4 and 6: SCK recordings are variable frame rate with ~1.4–2.1 s keyframe spacing; the GIF resampler must work from sample timestamps (it already plans to). `recordedDuration` has 1 s granularity.
- Section 6 step 1: `bytesPerRow` padding is real (24 bytes per row at 650 px); copy row by row as planned.
- Section 10: `~/Movies/<App>/` needs no TCC prompt.
- Section 8: SCK attributes capture to the responsible process; the real app must run from its signed bundle (an unbundled process is not even listed in `applications`).

## NSGo issues seen

For the main session to deduplicate and file:

1. A panel's `Show()` with no anchor always re-places it at its default spot clamped into `visibleFrame` with 8 pt insets (`internal/platform/macos/app.go:280-338`), discarding an earlier `SetWindowFrame`. There is no way to show a panel at an exact frame in one step (gap 1). Workaround: `Show()` then `SetWindowFrame` in the same `Post`, verified flash-free.
2. Panels fade in and out on show and hide (AppKit `animationBehavior`), with no option to turn it off for an overlay. Cosmetic.
3. `desktop.SetFullScreen` does nothing, silently, for a window of an app started with `nsgo.HideDock()`: the window has collectionBehavior 0, AppKit ignores `toggleFullScreen:`, and `internal/platform/macos/fullscreen.go:31-40` returns without a report. Giving the window `NSWindowCollectionBehaviorFullScreenPrimary` made it work. Not needed by v1.
4. `core.Scope.Post` does not run on the main thread on macOS (observed a GCD worker thread), so an app calling AppKit or other main-thread-only frameworks needs its own main-queue hop. Together with the copied block bridge, this is more evidence for nsgo-dev/nsgo#2828 (public GC-safe blocks, run on main, autorelease pools).
