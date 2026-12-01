//go:build windows || linux

package ffsink

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo-media/mediafile"
)

// openPlatformEncoder starts an MP4 writer through mediafile, which tries the platform's hardware encoders first (NVENC, Quick Sync, AMF, then Media Foundation on Windows; VAAPI, then OpenH264 for H.264 on Linux).
func openPlatformEncoder(path string, codec Codec, w, h, fps, quality int) (encoder, error) {
	wr, err := mediafile.CreateVideo(path, mediafile.VideoConfig{
		Container: mediafile.MP4,
		Video: mediafile.VideoStream{
			Codec:   string(codec),
			Width:   w,
			Height:  h,
			RateNum: fps,
			RateDen: 1,
			Quality: quality,
		},
	})
	if err != nil {
		// mediafile has no sentinel for this, only the message newVideoTrack writes (mediafile/tracks.go).
		if strings.Contains(err.Error(), "no "+string(codec)+" encoder opened") {
			return nil, fmt.Errorf("%w: %w", errNoEncoder, err)
		}
		return nil, fmt.Errorf("ffsink: %w", err)
	}
	return wr, nil
}
