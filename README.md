# Rec

**English** | [简体中文](README.zh-CN.md)

A lightweight screen recorder built with [NSGo](https://github.com/nsgo-dev/nsgo): pick a region, a window or a whole screen, record, trim, and save as MP4 or GIF.

It sits between the macOS screenshot toolbar, which only saves `.mov` and hides where the file went, and OBS, which is built for streaming. macOS comes first; Windows and Linux follow.

## Status

Early development. Not usable yet.

## Development

Requires Go 1.27.4 or later on macOS.

```sh
cd apps/rec
go tool nsgo dev .     # run with hot reload
go tool nsgo test .    # headless tests
```

## License

[Apache-2.0](LICENSE)
