//go:build !windows && !linux

package ffsink

import "errors"

// openPlatformEncoder fails on this platform, whose recorder encodes on its own (ScreenCaptureKit on macOS); ffsink_ffmpeg.go encodes on Windows and Linux.
func openPlatformEncoder(string, Codec, int, int, int, int) (encoder, error) {
	return nil, errors.ErrUnsupported
}
