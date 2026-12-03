// The offscreen document: the only context that holds the recording's streams, its AudioContext and its MediaRecorder, and the authority on the recording's state. It counts down, records into OPFS and tells the worker how it goes; the worker mirrors that into storage.session and the badge. Chrome's "Stop sharing" ends the video track, which stops the recording as Stop does.
import type { BackgroundMessage, Finalized, OffscreenMessage, OffscreenStatus } from "../shared/messages";
import { remove, updateMeta, writeMeta } from "../shared/recordings";
import type { Source } from "../shared/settings";
import { IDLE, type MicStatus, type RecState } from "../shared/state";
import { captureDisplay, captureMic, captureTab } from "./capture";
import { mix, type Mix } from "./mix";
import { openSink } from "./opfs";
import { pickMimeType, record, type Recording } from "./recorder";

type Session = {
  id: string;
  source: Source;
  // Set by stop or discard: whatever is still starting gives up at its next step.
  ended: boolean;
  streams: MediaStream[];
  mic: MicStatus;
  mix?: Mix;
  recording?: Recording;
  startedAt?: number;
};

let session: Session | null = null;
let state: RecState = IDLE;

function describe(e: unknown): string {
  return e instanceof Error ? `${e.name}: ${e.message}` : String(e);
}

// Fire and forget: a message the worker misses while Chrome restarts it is made up for by the next tick.
function send(msg: BackgroundMessage): void {
  chrome.runtime.sendMessage(msg).catch(() => undefined);
}

function tick(s: Extract<RecState, { phase: "countdown" | "recording" }>): void {
  state = s;
  send({ to: "background", type: "tick", state: s });
}

function release(s: Session): Promise<void> {
  for (const stream of s.streams) for (const t of stream.getTracks()) t.stop();
  return s.mix?.close().catch(() => undefined) ?? Promise.resolve();
}

function finish(result: Finalized): void {
  session = null;
  state = IDLE;
  send({ to: "background", type: "finalized", result });
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

async function start(req: Extract<OffscreenMessage, { type: "start" }>): Promise<void> {
  if (session) return;
  const s: Session = { id: req.id, source: req.source, ended: false, streams: [], mic: req.microphone ? "unavailable" : "off" };
  session = s;
  state = { phase: "starting", id: s.id, source: s.source };
  try {
    const captured = req.source === "tab" ? await captureTab(req.streamId!, req.tabAudio, req.tabSize) : await captureDisplay(req.source, req.tabAudio);
    s.streams.push(captured);
    // Ending the capture outside Reel (Chrome's "Stop sharing", closing the tab) stops the recording normally.
    captured.getVideoTracks()[0]?.addEventListener("ended", () => void stop(false));
    if (req.microphone) {
      const mic = await captureMic();
      if (mic) {
        s.streams.push(mic);
        s.mic = "on";
      }
    }
    for (let left = req.countdown; left > 0 && !s.ended; left--) {
      tick({ phase: "countdown", id: s.id, source: s.source, left });
      await sleep(1000);
    }
    // Stopped while the picker, the microphone or the countdown was waiting: stop() already reported the cancel, but streams that arrived since are still open.
    if (s.ended) return release(s);
    s.mix = mix({ captured, playback: req.source === "tab", mic: s.mic === "on" ? s.streams[1]! : null });
    const tracks = [...captured.getVideoTracks(), ...(s.mix.track ? [s.mix.track] : [])];
    const mimeType = pickMimeType((t) => MediaRecorder.isTypeSupported(t));
    s.startedAt = Date.now();
    await writeMeta({ id: s.id, createdAt: s.startedAt, source: s.source, mimeType, state: "recording" });
    const sink = await openSink(s.id);
    if (s.ended) {
      await sink.close();
      await remove(s.id);
      return release(s);
    }
    const recording = record(new MediaStream(tracks), { mimeType, videoBitsPerSecond: req.videoBitsPerSecond }, sink, (stats) => {
      if (!s.ended) tick({ phase: "recording", id: s.id, source: s.source, startedAt: s.startedAt!, mic: s.mic, ...stats });
    });
    s.recording = recording;
    tick({ phase: "recording", id: s.id, source: s.source, startedAt: s.startedAt, mic: s.mic, chunks: 0, bytes: 0, elapsedMs: 0 });
  } catch (e) {
    await release(s);
    if (session !== s) return;
    // Nothing was recorded; a Meta or an empty file already written would only wait for the daily cleanup.
    await remove(s.id).catch(() => undefined);
    // Cancelling Chrome's picker rejects with NotAllowedError ("Permission denied"); that is the user's choice, not a failure. "Permission denied by system" is the system's screen recording permission, which the popup explains.
    if (req.source !== "tab" && e instanceof DOMException && e.name === "NotAllowedError" && !/by system/i.test(e.message)) finish({ id: s.id, outcome: "cancelled", durationMs: 0, chunks: 0, bytes: 0 });
    else {
      session = null;
      state = IDLE;
      send({ to: "background", type: "error", id: s.id, error: describe(e) });
    }
  }
}

// Ends the session: before recording started it is cancelled and nothing is kept; otherwise the recording is written out and kept, or marked discarded for the worker to delete once the Undo window has passed.
async function stop(discard: boolean): Promise<void> {
  const s = session;
  if (!s || s.ended) return;
  s.ended = true;
  if (!s.recording) {
    await release(s);
    // A start still waiting on the picker or the writer finds s ended and returns; the worker learns now.
    finish({ id: s.id, outcome: "cancelled", durationMs: 0, chunks: 0, bytes: 0 });
    return;
  }
  state = { phase: "finalizing", id: s.id };
  let result: Finalized = { id: s.id, outcome: discard ? "discarded" : "kept", durationMs: 0, chunks: 0, bytes: 0 };
  try {
    const { stats, error } = await s.recording.stop();
    result = { ...result, durationMs: stats.elapsedMs, chunks: stats.chunks, bytes: stats.bytes, ...(error ? { error: describe(error) } : {}) };
  } finally {
    // Whatever failed, the tracks and the AudioContext go, so the tab is no longer captured and Chrome's sharing indicator disappears.
    await release(s);
    await updateMeta(s.id, discard ? { state: "discarded", discardedAt: Date.now(), durationMs: result.durationMs } : { state: "done", durationMs: result.durationMs, ...(result.error ? { error: result.error } : {}) }).catch((e) => {
      result.error ??= describe(e);
    });
    finish(result);
  }
}

chrome.runtime.onMessage.addListener((msg: OffscreenMessage, _sender, sendResponse) => {
  if (msg?.to !== "offscreen") return false;
  switch (msg.type) {
    case "start":
      void start(msg);
      return false;
    case "stop":
      void stop(false);
      return false;
    case "discard":
      void stop(true);
      return false;
    case "status":
      sendResponse({ state } satisfies OffscreenStatus);
      return false;
  }
});
