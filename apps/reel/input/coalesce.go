package input

import "time"

// moveBucket is the span of time within which appendMove keeps only the last pointer move: half a frame at 60 fps, the highest frame rate Reel records. Buckets are not aligned with a recording's frames, which start when its first frame does, so a move dropped at a frame's edge is stood in for by one at most a bucket later; in exchange a 1000 Hz mouse adds at most 120 moves a second instead of 1000.
const moveBucket = time.Second / 120

// appendMove appends r to events as it arrives, except that a Move, or a Drag, that falls in the same moveBucket as the last event, of the same Kind and Button, replaces it: the recorder keeps only the last move of a frame anyway (recorder's normalize), and a monitor that reports every hardware move would otherwise grow without bound over a long recording. Any other event, and any move after one, is appended.
func appendMove(events []Raw, r Raw) []Raw {
	if n := len(events); n > 0 && (r.Kind == Move || r.Kind == Drag) {
		if last := events[n-1]; last.Kind == r.Kind && last.Button == r.Button && last.Host/moveBucket == r.Host/moveBucket {
			events[n-1] = r
			return events
		}
	}
	return append(events, r)
}
