# Architecture

## Layout

| Path | What it holds |
| --- | --- |
| `apps/rec` | The Rec app: a Go module (`github.com/nsgo-dev/nsgo-rec/apps/rec`) with its `nsgo.yaml`. The NSGo command line is a `tool` of this module, run as `go tool nsgo`. |
| `.github/workflows` | CI: vet and the headless NSGo tests on macOS for every push and pull request. |

Documentation stays at the repository root; each app owns its own module, so apps added later do not share a dependency graph.

## Targets

`apps/rec/nsgo.yaml` builds `macos_arm64` only. Windows and Linux are planned; screen capture and encoding sit behind interfaces so their backends can be added per platform with build tags.
