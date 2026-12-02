// Spike offscreen document (#41): the only context that holds a MediaStream and a MediaRecorder. It plays a tab's audio back through an AudioContext, records 1-second chunks and appends them to OPFS with one of two writers, so the tests can compare what survives a crash.

import type { OffscreenRequest, ProbeResult, Tick, Writer } from "./messages";

type Sink = { write(chunk: Blob): Promise<void>; close(): Promise<void> };

type Session = {
  name: string;
  stream: MediaStream;
  recorder: MediaRecorder;
  sink: Sink;
  ctx: AudioContext;
  chunks: number;
  bytes: number;
  started: number;
  pending: Promise<void>;
  error?: unknown;
};

let session: Session | null = null;

function describe(e: unknown): string {
  return e instanceof Error ? `${e.name}: ${e.message}` : String(e);
}

const MIME_TYPES = ["video/webm;codecs=vp9,opus", "video/webm;codecs=vp8,opus", "video/webm;codecs=h264,opus"];

async function recordingFile(name: string): Promise<FileSystemFileHandle> {
  const root = await navigator.storage.getDirectory();
  const dir = await root.getDirectoryHandle("recordings", { create: true });
  return dir.getFileHandle(`${name}.webm`, { create: true });
}

// FileSystemWritableFileStream writes to a swap file that becomes the file only on close().
async function writableSink(name: string): Promise<Sink> {
  const writable = await (await recordingFile(name)).createWritable();
  return { write: (chunk) => writable.write(chunk), close: () => writable.close() };
}

// FileSystemSyncAccessHandle, only available in a dedicated worker, writes in place; each chunk is flushed.
async function syncSink(name: string): Promise<Sink> {
  const worker = new Worker("opfs.worker.js", { type: "module" });
  let seq = 0;
  const call = (msg: Record<string, unknown>, transfer: Transferable[] = []) =>
    new Promise<void>((resolve, reject) => {
      const id = ++seq;
      const onMessage = (e: MessageEvent) => {
        if (e.data.id !== id) return;
        worker.removeEventListener("message", onMessage);
        if (e.data.error) reject(new Error(e.data.error));
        else resolve();
      };
      worker.addEventListener("message", onMessage);
      worker.postMessage({ ...msg, id }, transfer);
    });
  await call({ op: "open", name });
  return {
    write: async (chunk) => {
      const buffer = await chunk.arrayBuffer();
      await call({ op: "write", buffer }, [buffer]);
    },
    close: async () => {
      await call({ op: "close" });
      worker.terminate();
    },
  };
}

async function audioLevel(analyser: AnalyserNode): Promise<number> {
  const data = new Float32Array(analyser.fftSize);
  let peak = 0;
  for (let i = 0; i < 10; i++) {
    analyser.getFloatTimeDomainData(data);
    for (const v of data) peak = Math.max(peak, Math.abs(v));
    await new Promise((r) => setTimeout(r, 50));
  }
  return peak;
}

async function start(name: string, stream: MediaStream, writer: Writer, playback: boolean): Promise<ProbeResult> {
  const ctx = new AudioContext();
  const tracks: MediaStreamTrack[] = [...stream.getVideoTracks()];
  let level: number | null = null;
  if (stream.getAudioTracks().length > 0) {
    const source = ctx.createMediaStreamSource(stream);
    // A captured tab is muted for the user until its audio is played back.
    if (playback) source.connect(ctx.destination);
    const analyser = ctx.createAnalyser();
    source.connect(analyser);
    const mixed = ctx.createMediaStreamDestination();
    source.connect(mixed);
    tracks.push(...mixed.stream.getAudioTracks());
    level = await audioLevel(analyser);
  }
  const mimeType = MIME_TYPES.find((t) => MediaRecorder.isTypeSupported(t)) ?? "";
  const recorder = new MediaRecorder(new MediaStream(tracks), { mimeType });
  const sink = writer === "sync" ? await syncSink(name) : await writableSink(name);
  const s: Session = { name, stream, recorder, sink, ctx, chunks: 0, bytes: 0, started: performance.now(), pending: Promise.resolve() };
  recorder.ondataavailable = (e) => {
    if (e.data.size === 0) return;
    // No link of the chain may reject: a rejected chain would skip every later chunk while the recording appears to go on. The first write error is kept for stop(), and a tick the worker misses (being torn down) is not a recording failure.
    s.pending = s.pending
      .then(() => sink.write(e.data))
      .then(
        () => {
          s.chunks++;
          s.bytes += e.data.size;
          const tick: Tick = { name, chunks: s.chunks, bytes: s.bytes, elapsedMs: Math.round(performance.now() - s.started) };
          chrome.runtime.sendMessage({ target: "background-tick", tick }).catch(() => undefined);
        },
        (err) => {
          s.error ??= err;
        },
      );
  };
  recorder.start(1000);
  session = s;
  const video = stream.getVideoTracks()[0]?.getSettings();
  return {
    ok: true,
    mimeType,
    writer,
    audioTracks: stream.getAudioTracks().length,
    videoTracks: stream.getVideoTracks().length,
    width: video?.width,
    height: video?.height,
    displaySurface: (video as { displaySurface?: string } | undefined)?.displaySurface,
    audioContextState: ctx.state,
    audioPeak: level,
  };
}

async function stop(): Promise<ProbeResult> {
  const s = session;
  if (!s) return { ok: false, error: "not recording" };
  session = null;
  // Whatever fails, the tracks, the file handle and the AudioContext are released, so the tab is no longer captured and Chrome's sharing indicator goes away.
  try {
    await new Promise<void>((resolve) => {
      s.recorder.onstop = () => resolve();
      s.recorder.stop();
    });
    await s.pending;
  } finally {
    for (const t of s.stream.getTracks()) t.stop();
    await s.sink.close().catch((err) => {
      s.error ??= err;
    });
    await s.ctx.close().catch(() => undefined);
  }
  if (s.error) return { ok: false, name: s.name, chunks: s.chunks, bytes: s.bytes, error: describe(s.error) };
  return { ok: true, name: s.name, chunks: s.chunks, bytes: s.bytes };
}

function withTimeout<T>(p: Promise<T>, ms: number): Promise<T | "pending"> {
  return Promise.race([p, new Promise<"pending">((r) => setTimeout(() => r("pending"), ms))]);
}

async function handle(msg: OffscreenRequest): Promise<ProbeResult> {
  switch (msg.type) {
    case "start-tab": {
      const constraint = { mandatory: { chromeMediaSource: "tab", chromeMediaSourceId: msg.streamId } };
      const stream = await navigator.mediaDevices.getUserMedia({ audio: constraint, video: constraint } as MediaStreamConstraints);
      return start(msg.name, stream, msg.writer, true);
    }
    case "start-display": {
      const pending = navigator.mediaDevices.getDisplayMedia({ video: true, audio: true });
      const got = await withTimeout(pending, msg.waitMs);
      // Still pending: the browser is showing its picker and waiting for the user.
      if (got === "pending") return { ok: false, pending: true, error: "picker still open" };
      return start(msg.name, got, "writable", false);
    }
    case "start-desktop": {
      const constraint = { mandatory: { chromeMediaSource: "desktop", chromeMediaSourceId: msg.streamId } };
      const stream = await navigator.mediaDevices.getUserMedia({ audio: msg.audio ? constraint : false, video: constraint } as MediaStreamConstraints);
      return start(msg.name, stream, "writable", false);
    }
    case "mic": {
      const state = (await navigator.permissions.query({ name: "microphone" as PermissionName })).state;
      const got = await withTimeout(navigator.mediaDevices.getUserMedia({ audio: true }), msg.waitMs).catch((e: Error) => e);
      if (got instanceof Error) return { ok: false, permission: state, error: describe(got) };
      if (got === "pending") return { ok: false, permission: state, pending: true, error: "no answer" };
      const tracks = got.getAudioTracks().length;
      for (const t of got.getTracks()) t.stop();
      return { ok: true, permission: state, audioTracks: tracks };
    }
    case "stop":
      return stop();
  }
}

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (msg?.target !== "offscreen") return false;
  handle(msg as OffscreenRequest).then(sendResponse, (e) => sendResponse({ ok: false, error: describe(e) }));
  return true;
});
