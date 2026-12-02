// The editor's trim range, in seconds from the start of the recording, as desktop Reel's media.Range and the editor's moveHandle (apps/reel/media/media.go, apps/reel/ui/editor.go): the handles snap to the recording's frames and stay at least a frame apart.

export type Range = { start: number; end: number };

// One frame's length at fps, the step of an arrow key on a handle; a second with Shift.
export function frameStep(fps: number): number {
  return fps > 0 ? 1 / fps : 1 / 30;
}

// t snapped to the nearest frame at fps.
export function snap(t: number, fps: number): number {
  const rate = 1 / frameStep(fps);
  // Dividing by the rate rather than multiplying by the step keeps whole seconds whole (30 / 30 is 1, 30 × (1 / 30) is not).
  return Math.round(t * rate) / rate;
}

// The range after moving its start (or end) to t: snapped to a frame, within [0, duration] and at least a frame from the other end.
export function moveHandle(r: Range, which: "start" | "end", t: number, duration: number, fps: number): Range {
  const step = frameStep(fps);
  const at = Math.min(Math.max(snap(t, fps), 0), duration);
  if (which === "start") return { start: Math.max(0, Math.min(at, r.end - step)), end: r.end };
  return { start: r.start, end: Math.min(duration, Math.max(at, r.start + step)) };
}

// The time at x pixels along a track width pixels wide showing duration seconds.
export function timeAt(x: number, width: number, duration: number): number {
  if (width <= 0) return 0;
  return Math.min(Math.max(x / width, 0), 1) * duration;
}

// Where t lies along the track, in percent.
export function percent(t: number, duration: number): number {
  return duration > 0 ? Math.min(Math.max(t / duration, 0), 1) * 100 : 0;
}

// A seek within the range: playback and clicks on the track stay inside the part that will be kept.
export function clampTo(r: Range, t: number): number {
  return Math.min(Math.max(t, r.start), r.end);
}
