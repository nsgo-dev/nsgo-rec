// Reading a recording and exporting it. Mediabunny reads the WebM MediaRecorder wrote (no duration or cues in it, so its length is computed by scanning) and converts the trimmed range to WebM or MP4 in one pass, copying what it can and encoding the rest; GIFs are made in gif.worker.ts. Every export is written to OPFS beside its recording, as recordings/<id>.export.<unique>.<ext>, so it never sits whole in memory and goes with the recording when that is deleted (src/shared/recordings.ts groups files by the id before the first dot). Each export gets a file of its own: one written in place of another would change a file a download or a second editor tab of the same recording is still reading.
import {
  ALL_FORMATS,
  BlobSource,
  Conversion,
  ConversionCanceledError,
  Input,
  Mp4OutputFormat,
  Output,
  StreamTarget,
  WebMOutputFormat,
  type VideoSample,
  canEncodeAudio,
  canEncodeVideo,
  type AudioCodec,
  type VideoCodec,
} from "mediabunny";
import { newId, recordingsDir } from "../shared/recordings";
import type { Format } from "../shared/settings";
import { drawFitted, type Size } from "./fit";
import type { Range } from "./trim";
import type { GifReply, GifRequest } from "./gif.worker";

// What the editor needs to know about a recording.
export type Probe = {
  // In seconds, computed from the packets since the WebM has no duration.
  duration: number;
  width: number;
  height: number;
  // The frame rate, for the handles' frame steps and the title's details: the average rounded to whole frames, since MediaRecorder's rate varies a little (29.97 or 30.09 for 30) and a grid of whole frames keeps whole seconds whole.
  fps: number;
  videoCodec: VideoCodec | null;
  // null when the recording has no sound.
  audio: { codec: AudioCodec | null; sampleRate: number; channels: number } | null;
};

export async function probe(file: Blob): Promise<Probe> {
  const input = new Input({ source: new BlobSource(file), formats: ALL_FORMATS });
  try {
    const video = await input.getPrimaryVideoTrack();
    if (!video) throw new Error("the recording has no video");
    const audio = await input.getPrimaryAudioTrack();
    const [duration, stats] = await Promise.all([input.computeDuration(), video.computePacketStats(120)]);
    return {
      duration,
      width: video.displayWidth,
      height: video.displayHeight,
      fps: Math.round(stats.averagePacketRate) || 30,
      videoCodec: video.codec,
      audio: audio ? { codec: audio.codec, sampleRate: audio.sampleRate, channels: audio.numberOfChannels } : null,
    };
  } finally {
    input.dispose();
  }
}

// The codecs an export is written with, null for a track left out.
export type Codecs = { video: VideoCodec; audio: AudioCodec | null };

// The codecs each format tries, in order: MP4 is H.264 where the browser can encode it, else VP9, with AAC, else Opus (Chrome on Linux has no AAC encoder, ARCHITECTURE.md, Chrome extension, 5); WebM is VP9 or VP8 with Opus.
const VIDEO_CODECS: Record<Exclude<Format, "gif">, VideoCodec[]> = { mp4: ["avc", "vp9"], webm: ["vp9", "vp8"] };
const AUDIO_CODECS: Record<Exclude<Format, "gif">, AudioCodec[]> = { mp4: ["aac", "opus"], webm: ["opus"] };

// The codecs to export p to format with: the recording's own where the format takes them, so they are copied rather than encoded again, else the first the browser can encode; null when it can encode none.
export function pickCodecs(format: Exclude<Format, "gif">, p: Pick<Probe, "videoCodec" | "audio">, canVideo: (c: VideoCodec) => boolean, canAudio: (c: AudioCodec) => boolean): Codecs | null {
  const videos = VIDEO_CODECS[format];
  const audios = AUDIO_CODECS[format];
  // A WebM keeps the recording's codec when it can, so nothing is encoded again; an MP4 is H.264 with AAC where the browser can encode them, else the next the recording already has or the browser can encode.
  const keep = <C extends string>(own: C | null | undefined, list: C[], can: (c: C) => boolean) => (format === "webm" && own && list.includes(own) ? own : list.find((c) => c === own || can(c)));
  const video = keep(p.videoCodec, videos, canVideo);
  if (!video) return null;
  if (!p.audio) return { video, audio: null };
  const audio = keep(p.audio.codec, audios, canAudio);
  return audio ? { video, audio } : null;
}

// What the browser can encode for this recording, checked with WebCodecs' isConfigSupported through Mediabunny.
export async function codecsFor(format: Exclude<Format, "gif">, p: Probe): Promise<Codecs | null> {
  const video = new Map<VideoCodec, boolean>();
  const audio = new Map<AudioCodec, boolean>();
  for (const c of VIDEO_CODECS[format]) video.set(c, await canEncodeVideo(c, { width: even(p.width), height: even(p.height) }));
  if (p.audio) for (const c of AUDIO_CODECS[format]) audio.set(c, await canEncodeAudio(c, { sampleRate: p.audio.sampleRate, numberOfChannels: p.audio.channels }));
  return pickCodecs(format, p, (c) => video.get(c) ?? false, (c) => audio.get(c) ?? false);
}

const even = (n: number) => Math.max(2, n - (n % 2));

// How a codec is named to the user; these names are not translated.
export const CODEC_NAMES: Record<string, string> = { avc: "H.264", hevc: "HEVC", vp9: "VP9", vp8: "VP8", av1: "AV1", aac: "AAC", opus: "Opus", vorbis: "Vorbis" };

export const EXTENSIONS: Record<Format, string> = { webm: ".webm", mp4: ".mp4", gif: ".gif" };

export const MIME_TYPES: Record<Format, string> = { webm: "video/webm", mp4: "video/mp4", gif: "image/gif" };

// A new OPFS file name for an export of recording id to format, unique by the time and a random suffix.
export function exportName(id: string, format: Format, unique = newId()): string {
  return `${id}.export.${unique}${EXTENSIONS[format]}`;
}

// Deletes an export's file; one already gone is fine.
export async function removeExport(name: string): Promise<void> {
  await (await recordingsDir()).removeEntry(name).catch(() => undefined);
}

// An export under way, written to the OPFS file name: done resolves to the file, or rejects with a Cancelled when cancel() stopped it, the file then deleted.
export type ExportJob = { name: string; done: Promise<File>; cancel(): void };

export class Cancelled extends Error {
  constructor() {
    super("cancelled");
    this.name = "Cancelled";
  }
}

async function exportFile(name: string): Promise<FileSystemFileHandle> {
  return (await recordingsDir()).getFileHandle(name, { create: true });
}

// Mediabunny's process step for an export encoded at out: a frame of another size is drawn into it by fit.ts, so the encoder always gets out.
function fitTo(out: Size): (sample: VideoSample) => VideoSample | OffscreenCanvas {
  const canvas = new OffscreenCanvas(out.width, out.height);
  const ctx = canvas.getContext("2d")!;
  return (sample) => {
    if (sample.displayWidth === out.width && sample.displayHeight === out.height) return sample;
    drawFitted(ctx, sample.toCanvasImageSource(), { width: sample.displayWidth, height: sample.displayHeight }, out);
    return canvas;
  };
}

// Converts range of the recording file, as probe read it, to WebM or MP4 with codecs. onProgress gets the share done, from 0 to 1.
export function exportVideo(file: Blob, id: string, format: Exclude<Format, "gif">, range: Range, codecs: Codecs, source: Pick<Probe, "width" | "height" | "videoCodec">, onProgress: (done: number) => void): ExportJob {
  const name = exportName(id, format);
  let conversion: Conversion | null = null;
  let cancelled = false;
  const done = (async () => {
    const handle = await exportFile(name);
    const writable = await handle.createWritable();
    const input = new Input({ source: new BlobSource(file), formats: ALL_FORMATS });
    try {
      const output = new Output({
        format: format === "mp4" ? new Mp4OutputFormat({ fastStart: false }) : new WebMOutputFormat(),
        // FileSystemWritableFileStream takes the positioned writes MP4 needs ({type: "write", position, data}).
        target: new StreamTarget(writable as unknown as WritableStream),
      });
      // The export's size is the recording's first, made even for H.264, whose encoders take even sizes only (a window can be an odd number of pixels). A recording whose video is copied keeps each frame's own size, which VP8 and VP9 carry in the stream; one encoded again is out throughout, its frames fitted into it.
      const out = codecs.video === "avc" ? { width: even(source.width), height: even(source.height) } : { width: source.width, height: source.height };
      const encode = codecs.video !== source.videoCodec || out.width !== source.width || out.height !== source.height;
      conversion = await Conversion.init({
        input,
        output,
        trim: { start: range.start, end: range.end },
        video: { codec: codecs.video, ...(encode ? { process: fitTo(out), processedWidth: out.width, processedHeight: out.height } : {}) },
        audio: codecs.audio ? { codec: codecs.audio } : { discard: true },
        showWarnings: false,
      });
      if (!conversion.isValid) throw new Error(`cannot convert: ${conversion.discardedTracks.map((d) => `${d.track.type} ${d.reason}`).join(", ")}`);
      if (cancelled) throw new Cancelled();
      conversion.onProgress = (p) => onProgress(Math.min(1, Math.max(0, p)));
      await conversion.execute();
      return handle.getFile();
    } catch (e) {
      // A cancelled or failed conversion drops the writable's swap file and the empty file made for it.
      await writable.abort().catch(() => undefined);
      await removeExport(name);
      throw cancelled || e instanceof ConversionCanceledError ? new Cancelled() : e;
    } finally {
      input.dispose();
    }
  })();
  return {
    name,
    done,
    cancel() {
      cancelled = true;
      void conversion?.cancel();
    },
  };
}

// Encodes range of the recording file as a GIF in a worker, at fps and scale percent, and writes it to OPFS.
export function exportGif(file: Blob, id: string, range: Range, fps: number, scale: number, onProgress: (done: number) => void): ExportJob {
  const name = exportName(id, "gif");
  const worker = new Worker(new URL("./gif.worker.ts", import.meta.url), { type: "module" });
  let reject: (e: unknown) => void = () => undefined;
  let cancelled = false;
  const done = new Promise<File>((resolve, rej) => {
    reject = rej;
    worker.onerror = (e) => rej(new Error(e.message || "the GIF worker failed"));
    worker.onmessage = async (e: MessageEvent<GifReply>) => {
      const r = e.data;
      if (r.type === "progress") return onProgress(r.done);
      worker.terminate();
      if (r.type === "error") return rej(new Error(r.error));
      try {
        const handle = await exportFile(name);
        const writable = await handle.createWritable();
        await writable.write(r.gif as Uint8Array<ArrayBuffer>);
        await writable.close();
        // Cancelled while the file was written: the job already rejected, so nothing will use it.
        if (cancelled) return await removeExport(name);
        resolve(await handle.getFile());
      } catch (err) {
        await removeExport(name);
        rej(err);
      }
    };
  });
  worker.postMessage({ file, options: { fps, scale, start: range.start, end: range.end } } satisfies GifRequest);
  return {
    name,
    done,
    cancel() {
      cancelled = true;
      worker.terminate();
      reject(new Cancelled());
    },
  };
}
