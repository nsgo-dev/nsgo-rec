// Records a stream with MediaRecorder into a Sink, one chunk a second. The pattern is the spike's (ARCHITECTURE.md, Chrome extension, 4): the chain of writes never rejects, so one failed write cannot silently skip every later chunk; the first error is kept and reported by stop().
import type { Sink } from "./opfs";

// The recording types to try, best first; WebM appends chunk by chunk, so what a crash leaves is still readable.
export const MIME_TYPES = ["video/webm;codecs=vp9,opus", "video/webm;codecs=vp8,opus", "video/webm;codecs=h264,opus", "video/webm"];

// The first type the browser records, or "" to let MediaRecorder choose.
export function pickMimeType(isSupported: (type: string) => boolean): string {
  return MIME_TYPES.find((t) => isSupported(t)) ?? "";
}

export type Stats = { chunks: number; bytes: number; elapsedMs: number };

export type Recording = {
  mimeType: string;
  // Stops the recorder, waits for every chunk to be written and closes the sink, whatever failed; error is the first failure.
  stop(): Promise<{ stats: Stats; error?: unknown }>;
};

// The recorder's options: the type pickMimeType chose ("" lets MediaRecorder choose) and the video bitrate of the settings' tier.
export function recorderOptions(mimeType: string, videoBitsPerSecond: number): MediaRecorderOptions {
  return { ...(mimeType ? { mimeType } : {}), videoBitsPerSecond };
}

// Starts recording stream into sink; onChunk follows each chunk written, for the progress the worker shows.
export function record(stream: MediaStream, o: { mimeType: string; videoBitsPerSecond: number }, sink: Sink, onChunk: (stats: Stats) => void): Recording {
  const mimeType = o.mimeType;
  const recorder = new MediaRecorder(stream, recorderOptions(mimeType, o.videoBitsPerSecond));
  const started = performance.now();
  const stats: Stats = { chunks: 0, bytes: 0, elapsedMs: 0 };
  let pending = Promise.resolve();
  let error: unknown;
  recorder.ondataavailable = (e) => {
    if (e.data.size === 0) return;
    pending = pending
      .then(() => sink.write(e.data))
      .then(
        () => {
          stats.chunks++;
          stats.bytes += e.data.size;
          stats.elapsedMs = Math.round(performance.now() - started);
          onChunk({ ...stats });
        },
        (err) => {
          error ??= err;
        },
      );
  };
  recorder.start(1000);
  return {
    mimeType: recorder.mimeType || mimeType,
    async stop() {
      try {
        if (recorder.state !== "inactive") {
          await new Promise<void>((resolve) => {
            recorder.onstop = () => resolve();
            recorder.stop();
          });
        }
        await pending;
      } finally {
        await sink.close().catch((err) => {
          error ??= err;
        });
      }
      stats.elapsedMs = Math.round(performance.now() - started);
      return { stats: { ...stats }, error };
    },
  };
}
