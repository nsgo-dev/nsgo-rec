# Architecture

## Layout

| Path | What it holds |
| --- | --- |
| `apps/reel` | The Reel app: a Go module (`github.com/nsgo-dev/nsgo-reel/apps/reel`) with its `nsgo.yaml`. The NSGo command line is a `tool` of this module, run as `go tool nsgo`. |
| `apps/website` | The site at reel.nsgo.dev: TanStack Start (React) with TanStack Router file routes (English at `/`, Simplified Chinese at `/zh/`, and a catch-all prerendered to `404.html`), TanStack Query for the latest GitHub release, Tailwind CSS v4 with the design tokens as theme variables, Vite and Bun. Every route is prerendered to static HTML in `dist/client`; the copy of both languages lives in one typed dictionary, `src/i18n.ts`. |
| `.github/workflows` | CI (`ci.yml`): vet and the headless NSGo tests on macOS, Windows and Linux, and a Windows and Linux cross-vet from macOS, for every push and pull request. `website.yml` typechecks and builds `apps/website` for pull requests that touch it and publishes it to GitHub Pages from `main`. |

Documentation stays at the repository root; each app owns its own module, so apps added later do not share a dependency graph.

## Packages of `apps/reel`

| Package | What it holds |
| --- | --- |
| `.` (`app.go`) | `main` and `App(deps)`: the menu bar app with no Dock icon that runs until the user quits, a `ui.Controller` over the platform's `recorder.New()` and `media.New()`, an `output.Output` in the app's cache (made at start, which deletes the files earlier runs left there more than 24 hours ago, `output.StaleAge`) and the `gif/export` encoder, the wiring of the views into `Controller.Views`, and the alert that shows errors. Tests pass fakes in `deps`. |
| `ui` | `state.go`: the `Controller`, the state machine from selection to saved file (idle, selecting, countdown, starting, recording, stopping, editing, exporting), its signals, notices and actions, and the `Deps`, `Views`, `Output` and `GIFEncoder` it works with. An `Export` carries zoom segments; when one shows in its range, the Controller builds a `zoom.Camera` over the master's pointer sidecar and re-encodes an MP4 through `Media.Render` or hands the camera to the GIF encoder as its view, and otherwise cuts or copies as before. The design lives in `theme.go` (colors, radii, shadows, motion and fonts), `kit.go` (the shared controls: buttons, switches, segmented controls, toasts, the floating surface, the recording dot) and `brand.go` (the mark and the menu bar icon from `brand/*.svg`). The views live beside them, each in its own file: `tray.go` (the menu bar icon and its menu, with `trayicon.go` drawing the mark as a PNG for Linux's tray), `panel.go` (the quick panel under the icon), `hotkey.go` (the global shortcut, and the zoom-marker shortcut held only while recording), `overlay.go` (selection, countdown and recording frame), `regionpick.go` (a region chosen on a frozen frame where panels cannot cover the screen), `hud.go` (the floating recording bar and its capsule, which flash a zoom glyph when `Controller.MarkZoom` records a zoom mark, and the toast panel), `editor.go` (the processing panel) with `editor_zoom.go` (its zoom: the track of segments planned from the pointer sidecar or added by hand, their controls, and the preview transformed by the same `zoom.Camera` as the exports), `settings.go`, `about.go` (the acknowledgements window), `onboarding.go` (the first run) and `permission.go` (its Screen Recording step). |
| `geom` | Rectangles in points, global and display-local coordinates, and even pixel sizes for the encoder. |
| `recorder` | The capture interfaces (`Recorder`, `Session`, `Target`, `Options`), the `Caps` each recorder reports so the UI picks its flow by capability rather than by GOOS, the optional `StillGrabber` for selecting a region on a frozen frame, `ErrPickerCancelled` for a dismissed system picker, and `Options.Input`, which asks for the pointer sidecar next to the movie where `Caps.Input` says the recorder writes one, with `Session.Mark` adding zoom marks to it; `align.go` turns what the input monitor saw into the sidecar in pure Go (times from the movie's t=0, positions normalized to its frame, following a window target's sampled frame). `recorder_darwin.go` implements them with ScreenCaptureKit's `SCRecordingOutput`, taking t=0 from `recordingOutputDidStartRecording:`, while Windows, Linux and the rest get `errors.ErrUnsupported` and empty `Caps`. |
| `input` | The pointer sidecar, `rec-<ns>.input.json` beside `rec-<ns>.mp4` (`Path`): a `Track` of moves, presses, releases, drags and zoom marks, in nanoseconds from the movie's start and normalized to its frame, with `Save` and `Load`. `Monitor` is the contract for watching the pointer system-wide: `monitor_darwin.go` is an NSEvent global monitor, installed and removed on the main thread, which needs no permission and never sees clicks on Reel's own windows; the other platforms return `errors.ErrUnsupported` from `Start` until they have a monitor of their own. |
| `zoom` | Auto-zoom as pure functions: `Plan` clusters clicks into `Auto` segments and turns zoom marks into manual ones, `Merge` replans without touching what the user made, and a `Camera` gives the viewport at any file time (`At`), following the pointer with a dead zone and a critically damped spring. `Crop` draws a viewport of a frame with bilinear filtering for the exports that draw frames themselves. |
| `media` | `Probe`, `Trim` (passthrough, frame-exact through the edit list), `Render` (a constant frame rate re-encode that trims and applies a `View`, the zoom camera, in one pass) and `Frames` (decoded BGRA with sample timestamps, as recordings are variable frame rate); AVFoundation on macOS, where `Render` is an export session with a video composition whose layer transform ramps follow the view sampled 30 times a second. |
| `gif/export`, `gif/enc` | Pure Go GIF export. `gif/export` reads frames through `media.Media`, resamples them by timestamp, builds one palette and writes only what changed, cropping each frame to its `Options.View` with `zoom.CropBand` when it has one; `export.WriteFile` does the work of a `ui.GIFEncoder`. `gif/enc` is the streaming writer, a fork of Go's `image/gif` that compresses frames in parallel. |
| `output` | Temporary and saved file names (the user's title, or the recording's time, numbered " 2", " 3" when taken), the save directory, the clipboard; implements `ui.Output`, whose `Remove` deletes a recording's pointer sidecar with it. |
| `settings` | The preferences, stored as JSON under the storage key `settings.v1`; missing fields keep their defaults, except that settings stored before onboarding existed count as onboarded. |
| `internal/objcx` | macOS only: frameworks, classes, Foundation and CoreMedia values, one-time class registration and dispatch queues, the uptime clock NSEvent timestamps use, and the CoreGraphics calls for the pointer's location and a window's bounds, on top of purego and NSGo's `apple` package. |
| `fakes/*` | Deterministic `recorder`, `media` and `ui.Output` implementations for tests only. |

The UI depends only on interfaces: `app.go` passes the platform's implementations in `ui.Deps`, and tests pass `fakes`. Platform code sits in `_darwin.go` files; the other platforms share an `_unsupported.go` implementation returning `errors.ErrUnsupported`, whose `New` comes from `_stub_windows.go` and `_stub_linux.go` (`media_stub.go` for both in `media`) until each platform's backend replaces them, and from `_other.go` everywhere else, so the module vets and tests on every GOOS.

Tests that need the real screen and AVFoundation are tagged `darwin && integration` (`recorder/*_integration_test.go`, `media/media_darwin_integration_test.go`); `recorder/pipeline_integration_test.go` runs the whole path from a region recording through a trim to a GIF. `app_test.go` drives the whole app headless over `fakes` and the real GIF exporter.

## Views

`ui.Controller` holds the state; views read it through its getters (`State`, `CountdownLeft`, `Stats`, `Master`, `Progress`, ...), which subscribe the computation reading them, and act through its methods (`StartSelect`, `Select`, `Stop`, `Save`, ...). Views never call each other. `app.go` builds the Controller, then fills `Controller.Views` with the functions that open and close each view (`OpenOverlay`, `OpenEditor`, `OpenPermission`, `OpenOnboarding`, `OpenSettings`, ...), so every view file compiles and tests on its own, and calls `Controller.Start`, which opens the onboarding on first launch. The tray opens its quick panel itself, and the HUD opens and closes its panels as the Controller's state changes.

## Platforms in the views

The views choose their flow by what the recorder reports (`Controller.Caps`, `recorder.Caps`) and by what NSGo says of the window they are in, never by GOOS:

- `Caps.PickDisplay` and `Caps.PickWindow`: the Controller starts recording at once (`startPicked`), without the overlay or a countdown, and `Recorder.Start` opens the system's picker; `ErrPickerCancelled` goes back to idle without a word.
- `Caps.Still`: the overlay asks the recorder for a frame of the display (`recorder.StillGrabber`) and the region picker shows it full screen to drag a region on; nothing shows over the screen afterwards.
- `Caps.ExcludesSelf` false: the HUD and the toasts stay away while recording, and a whole display gets no frame, which would be recorded along its edges.
- `Caps.ShowClicks` false greys out Highlight clicks, and a recorder that neither lists windows nor picks them offers no window target (`Controller.CanChoose`).
- An overlay panel that is not transparent (`desktop.Transparent`), as on X11 without a compositor, outlines the choice without dimming the screen.
- Every window and panel opens with `ExcludeFromCapture`; shortcuts are written by `core.KeyLabel` for the platform; the onboarding leaves out the Screen Recording step where the permission is `core.PermissionNotGated`; the save folder is `output.DefaultDir`. The tray takes Reel's view on macOS and Windows (16 points wide there) and a PNG on Linux, whose StatusNotifierItem shows no view; outside macOS its tooltip carries what the title would.

NSGo answers whether a window can be placed (`desktop.CanPlaceWindows`) only in that window's scope, never in the app's, so the views cannot hide the region where the overlay's panels could not be placed before opening one; they rely on `Caps.Still` instead.

## Threads

- The Controller and the views run on NSGo's graph goroutine. Work that blocks (starting and stopping a recording, trimming, encoding, saving) runs on goroutines that hand results back with `core.Scope.Post`, which any goroutine may call.
- ScreenCaptureKit and AVFoundation call back on their own dispatch queues, never the main thread; those callbacks only signal Go channels or `Post`. Objective-C calls made off the main thread are wrapped in `apple.WithAutoreleasePool`, and blocks come from `apple.NewBlock`, never purego's `objc.NewBlock`.
- `Scope.Post` does not run on the main thread on macOS either: the few AppKit calls the app makes itself go through `apple.OnMain`.

## Targets

`apps/reel/nsgo.yaml` builds `macos_arm64` only, for macOS 15 and later (`apple.info.LSMinimumSystemVersion`), as `SCRecordingOutput` needs it. Windows and Linux are planned; capture and encoding sit behind interfaces so their backends can be added per platform with build tags.

## Releasing Windows and Linux builds

Those builds ship FFmpeg's libraries from nsgo-media, which `nsgo build` downloads and puts beside the executable with their notices in `THIRD_PARTY_NOTICES.txt` and `core.ThirdPartyNotices()`, shown in Settings › About › Acknowledgements. The LGPL 2.1 asks for their source from where the app is downloaded, so every GitHub Release of Reel with a Windows or Linux build attaches the source files of the nsgo-media FFmpeg release the build used (for `ffmpeg-9.0.2-4`: `ffmpeg-9.0.2.tar.xz`, `lame-3.100.tar.gz` and `ffmpeg.patch`); a link to nsgo-media's release is not enough. [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES) says what ships under which license; Reel's license terms allow replacing the libraries and reverse engineering to debug that, and Reel uses no FFmpeg trademark. Codec patents are Reel's own to settle, including those of the OpenH264 encoder, which nsgo-media builds from source and so outside Cisco's binary license.
