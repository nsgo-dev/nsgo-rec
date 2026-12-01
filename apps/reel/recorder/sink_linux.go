package recorder

import (
	"errors"
	"fmt"
)

// frameSink is the encoder a Linux recording hands its frames to: internal/ffsink over nsgo-media's mediafile, which paces them to a constant frame rate, converts and letterboxes them, and writes the MP4.
type frameSink interface {
	// Push queues one frame; the sink copies what it keeps, so f.px may be reused once Push returns.
	Push(f frame)
	// Close finishes the file.
	Close() error
	// Abort stops writing and deletes what was written.
	Abort() error
	// Bytes is the size written so far.
	Bytes() int64
}

// openSink opens the encoder for a recording of w×h frames at fps into path, and sinkCodecs lists the codecs this machine can encode. Both are nil until the encoder is linked in; until then Codecs and Start fail with errNoEncoder while windows, stills and capture work.
var (
	openSink   func(path string, codec Codec, w, h, fps int) (frameSink, error)
	sinkCodecs func() []Codec
)

var errNoEncoder = fmt.Errorf("recorder: no video encoder is linked into this build: %w", errors.ErrUnsupported)
