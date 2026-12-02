// Spike probe page (#41): an extension page whose window.spike the Playwright tests call. It stands in for the popup, the permission page and the editor.

import {
  ALL_FORMATS,
  BlobSource,
  CanvasSource,
  Conversion,
  Input,
  Mp4OutputFormat,
  Output,
  QUALITY_MEDIUM,
  StreamTarget,
  WebMOutputFormat,
  canEncodeAudio,
  canEncodeVideo,
  getFirstEncodableAudioCodec,
  getFirstEncodableVideoCodec,
  type AudioCodec,
  type VideoCodec,
} from "mediabunny";
import { encodeGif, type GifOptions } from "./gif";
import type { ProbeResult } from "./messages";

function describe(e: unknown): string {
  return e instanceof Error ? `${e.name}: ${e.message}` : String(e);
}

async function dir(path: string): Promise<FileSystemDirectoryHandle> {
  let d = await navigator.storage.getDirectory();
  for (const part of path.split("/").filter(Boolean)) d = await d.getDirectoryHandle(part, { create: true });
  return d;
}

async function file(path: string): Promise<File> {
  const parts = path.split("/");
  const name = parts.pop()!;
  return (await (await dir(parts.join("/"))).getFileHandle(name)).getFile();
}

async function writer(path: string): Promise<FileSystemWritableFileStream> {
  const parts = path.split("/");
  const name = parts.pop()!;
  return (await (await dir(parts.join("/"))).getFileHandle(name, { create: true })).createWritable();
}

async function inspect(blob: Blob) {
  const input = new Input({ source: new BlobSource(blob), formats: ALL_FORMATS });
  const tracks = await input.getTracks();
  return {
    bytes: blob.size,
    mimeType: await input.getMimeType(),
    metadataDuration: await input.getDurationFromMetadata(),
    duration: await input.computeDuration(),
    tracks: await Promise.all(
      tracks.map(async (t) =>
        t.isVideoTrack()
          ? { type: "video", codec: t.codec, width: t.displayWidth, height: t.displayHeight }
          : t.isAudioTrack()
            ? { type: "audio", codec: t.codec, sampleRate: t.sampleRate, channels: t.numberOfChannels }
            : { type: t.type },
      ),
    ),
  };
}

const VIDEO_CONFIGS: Record<string, string> = { avc: "avc1.640028", hevc: "hvc1.1.6.L120.B0", vp9: "vp09.00.40.08", vp8: "vp8", av1: "av01.0.08M.08" };
const AUDIO_CONFIGS: Record<string, string> = { aac: "mp4a.40.2", opus: "opus", mp3: "mp3", flac: "flac" };
const RECORDER_TYPES = [
  "video/webm;codecs=vp9,opus",
  "video/webm;codecs=vp8,opus",
  "video/webm;codecs=h264,opus",
  "video/webm;codecs=av1,opus",
  "video/mp4;codecs=avc1,mp4a.40.2",
  "video/mp4;codecs=avc1,opus",
  "video/mp4",
];

async function encoders() {
  const video: Record<string, unknown> = {};
  for (const [name, codec] of Object.entries(VIDEO_CONFIGS)) {
    const base = { codec, width: 1920, height: 1080, bitrate: 8_000_000, framerate: 30 };
    const support = async (hardwareAcceleration: HardwareAcceleration) =>
      (await VideoEncoder.isConfigSupported({ ...base, hardwareAcceleration }).catch(() => ({ supported: false }))).supported ?? false;
    video[name] = {
      software: await support("prefer-software"),
      hardware: await support("prefer-hardware"),
      mediabunny: await canEncodeVideo(name as VideoCodec, { width: 1920, height: 1080 }),
    };
  }
  const audio: Record<string, unknown> = {};
  for (const [name, codec] of Object.entries(AUDIO_CONFIGS)) {
    const r = await AudioEncoder.isConfigSupported({ codec, sampleRate: 48000, numberOfChannels: 2, bitrate: 128_000 }).catch(() => ({ supported: false }));
    audio[name] = { webcodecs: r.supported ?? false, mediabunny: await canEncodeAudio(name as AudioCodec, { sampleRate: 48000, numberOfChannels: 2 }) };
  }
  const recorder = Object.fromEntries(RECORDER_TYPES.map((t) => [t, MediaRecorder.isTypeSupported(t)]));
  return { userAgent: navigator.userAgent, platform: (navigator as { userAgentData?: { platform: string } }).userAgentData?.platform, video, audio, recorder };
}

// Trims [start, end) of a recording in OPFS into exports/, written through a FileSystemWritableFileStream so the output never sits whole in memory.
async function convert(source: string, format: "mp4" | "webm", start: number, end: number) {
  const t0 = performance.now();
  const input = new Input({ source: new BlobSource(await file(source)), formats: ALL_FORMATS });
  const videoCodec = await getFirstEncodableVideoCodec(format === "mp4" ? ["avc", "vp9"] : ["vp9", "vp8"]);
  const audioCodec = await getFirstEncodableAudioCodec(format === "mp4" ? ["aac", "opus"] : ["opus"]);
  const outPath = `exports/${source.split("/").pop()!.replace(/\.\w+$/, "")}.${format}`;
  const writable = await writer(outPath);
  const output = new Output({
    format: format === "mp4" ? new Mp4OutputFormat({ fastStart: false }) : new WebMOutputFormat(),
    target: new StreamTarget(writable as unknown as WritableStream),
  });
  const conversion = await Conversion.init({
    input,
    output,
    trim: { start, end },
    video: { codec: videoCodec ?? undefined },
    audio: { codec: audioCodec ?? undefined },
  });
  if (!conversion.isValid) return { ok: false, discarded: conversion.discardedTracks.map((d) => d.reason) };
  await conversion.execute();
  const ms = Math.round(performance.now() - t0);
  return { ok: true, videoCodec, audioCodec, ms, output: await inspect(await file(outPath)) };
}

// A screen-like source for the GIF timing: text, a moving block and a ticking counter on a light background, encoded faster than real time.
async function synth(seconds: number, width: number, height: number, fps: number) {
  const canvas = new OffscreenCanvas(width, height);
  const g = canvas.getContext("2d")!;
  const writable = await writer("recordings/synth.webm");
  const output = new Output({ format: new WebMOutputFormat(), target: new StreamTarget(writable as unknown as WritableStream) });
  const source = new CanvasSource(canvas, { codec: "vp9", bitrate: QUALITY_MEDIUM });
  output.addVideoTrack(source, { frameRate: fps });
  await output.start();
  for (let i = 0; i < seconds * fps; i++) {
    g.fillStyle = "#f7f7f8";
    g.fillRect(0, 0, width, height);
    g.fillStyle = "#1f2937";
    g.font = `${Math.round(height / 30)}px sans-serif`;
    for (let line = 0; line < 20; line++) g.fillText(`Line ${line + 1}: the quick brown fox jumps over the lazy dog`, width / 20, (line + 2) * (height / 24));
    g.fillStyle = "#E11D48";
    g.fillRect(((i * 8) % (width - 120)) | 0, height * 0.75, 120, 80);
    g.fillText(`frame ${i}`, width * 0.8, height * 0.95);
    await source.add(i / fps, 1 / fps);
  }
  await output.finalize();
  return inspect(await file("recordings/synth.webm"));
}

async function gifInWorker(source: string, options: GifOptions) {
  const blob = await file(source);
  const worker = new Worker("gif.worker.js", { type: "module" });
  try {
    const result = await new Promise<{ stats?: unknown; gif?: Uint8Array; error?: string }>((resolve) => {
      worker.onmessage = (e) => resolve(e.data);
      worker.postMessage({ file: blob, options });
    });
    if (result.error) return { ok: false, error: result.error };
    return { ok: true, stats: result.stats, check: result.gif ? gifCheck(result.gif) : null };
  } finally {
    worker.terminate();
  }
}

// Peak JS heap while encoding on the page's thread (performance.memory, precise with --enable-precise-memory-info). Canvas backing stores are outside the JS heap.
async function gifOnPage(source: string, options: GifOptions) {
  const memory = () => (performance as unknown as { memory: { usedJSHeapSize: number } }).memory.usedJSHeapSize;
  const before = memory();
  let peak = before;
  const { gif, stats } = await encodeGif(await file(source), options, () => {
    peak = Math.max(peak, memory());
  });
  return { ok: true, stats, heapBeforeMB: +(before / 2 ** 20).toFixed(1), heapPeakMB: +(peak / 2 ** 20).toFixed(1), check: gifCheck(gif) };
}

function gifCheck(gif: Uint8Array) {
  const header = String.fromCharCode(...gif.subarray(0, 6));
  return { header, width: gif[6]! | (gif[7]! << 8), height: gif[8]! | (gif[9]! << 8), trailer: gif[gif.length - 1] === 0x3b };
}

async function opfs(path = "recordings") {
  const out: Record<string, number> = {};
  for await (const [name, handle] of (await dir(path)) as unknown as AsyncIterable<[string, FileSystemHandle]>) {
    if (handle.kind === "file") out[name] = (await (handle as FileSystemFileHandle).getFile()).size;
  }
  return out;
}

async function estimate() {
  const e = await navigator.storage.estimate();
  return { quota: e.quota, usage: e.usage, persisted: await navigator.storage.persisted() };
}

async function mic(): Promise<ProbeResult> {
  try {
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    for (const t of stream.getTracks()) t.stop();
    return { ok: true };
  } catch (e) {
    return { ok: false, error: describe(e) };
  }
}

const spike = {
  send: (msg: Record<string, unknown>): Promise<ProbeResult> => chrome.runtime.sendMessage({ target: "background", ...msg }),
  local: () => chrome.storage.local.get(),
  session: () => chrome.storage.session.get(),
  setLocal: (items: Record<string, unknown>) => chrome.storage.local.set(items),
  warnings: (manifest: object) => chrome.management.getPermissionWarningsByManifest(JSON.stringify(manifest)),
  commands: () => chrome.commands.getAll(),
  inspect: async (path: string) => inspect(await file(path)),
  encoders,
  convert,
  synth,
  gifInWorker,
  gifOnPage,
  opfs,
  estimate,
  mic,
};

declare global {
  interface Window {
    spike: typeof spike;
  }
}
window.spike = spike;
document.title = "ready";
