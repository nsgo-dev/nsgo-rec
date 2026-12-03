// The GIF export, run in gif.worker.ts: Mediabunny's VideoSampleSink gives frames by timestamp, each drawn at the GIF's size (fit.ts), gifenc builds one global palette from frames sampled across the range, and every later frame writes only the pixels that changed, as desktop Reel's gif/export does. gifenc's writeFrame has no frame offset, so an unchanged pixel becomes the transparent index over the previous frame (dispose 1) instead of a cropped rectangle; LZW compresses those runs to almost nothing (ARCHITECTURE.md, Chrome extension, 5).
import { ALL_FORMATS, BlobSource, Input, VideoSampleSink, type VideoSample } from "mediabunny";
import { GIFEncoder, applyPalette, quantize } from "gifenc";
import { gifSize, gifTimes } from "./estimate";
import { drawFitted } from "./fit";

export type GifOptions = { fps: number; scale: number; start: number; end: number };
export type GifResult = { gif: Uint8Array; frames: number; width: number; height: number };

// The palette index of a pixel that did not change; the palette has 255 colors so it stays free.
export const TRANSPARENT = 255;
const PALETTE_SAMPLES = 8;

// The pixels of sample at the GIF's size, drawn into ctx's canvas; the sample is closed.
function pixels(ctx: OffscreenCanvasRenderingContext2D, sample: VideoSample): Uint8ClampedArray {
  const { width, height } = ctx.canvas;
  try {
    drawFitted(ctx, sample.toCanvasImageSource(), { width: sample.displayWidth, height: sample.displayHeight }, { width, height });
  } finally {
    sample.close();
  }
  return ctx.getImageData(0, 0, width, height).data;
}

// The pixels of index that differ from prev, with every other pixel transparent, to draw over the previous frame.
export function delta(index: Uint8Array, prev: Uint8Array): Uint8Array {
  const out = new Uint8Array(index.length);
  for (let i = 0; i < index.length; i++) out[i] = index[i] === prev[i] ? TRANSPARENT : index[i]!;
  return out;
}

// The delay of frame i at fps, in milliseconds. GIF delays are whole centiseconds, so 1000 / fps rounded per frame drifts (70 ms a frame at 15 fps plays 15 s as 15.75 s); rounding the cumulative timestamps instead spreads the error so the frames always add up to the clip's length.
export function frameDelay(i: number, fps: number): number {
  return (Math.round(((i + 1) * 100) / fps) - Math.round((i * 100) / fps)) * 10;
}

// Writes a GIF's frames, given as palette indices, one for each timestamp, or null where the recording gave no frame at that time. A frame is written once the next one is known, so a missing frame's time goes to the frame shown before it (or, before the first, to the first) and the GIF keeps the range's length.
export function gifWriter(width: number, height: number, palette: number[][], fps: number) {
  const full = [...palette];
  while (full.length < 256) full.push([0, 0, 0]);
  const enc = GIFEncoder({ initialCapacity: 1 << 20 });
  let prev: Uint8Array | null = null;
  let pending: { index: Uint8Array; first: boolean; delay: number } | null = null;
  let lead = 0;
  let slot = 0;
  let frames = 0;
  const flush = () => {
    if (!pending) return;
    if (pending.first) enc.writeFrame(pending.index, width, height, { palette: full, delay: pending.delay, repeat: 0 });
    else enc.writeFrame(pending.index, width, height, { delay: pending.delay, transparent: true, transparentIndex: TRANSPARENT, dispose: 1 });
    frames++;
  };
  return {
    add(index: Uint8Array | null): void {
      const d = frameDelay(slot++, fps);
      if (!index) {
        if (pending) pending.delay += d;
        else lead += d;
        return;
      }
      flush();
      pending = { index: prev ? delta(index, prev) : index, first: prev === null, delay: d + lead };
      lead = 0;
      prev = index;
    },
    finish(): { gif: Uint8Array; frames: number } {
      flush();
      pending = null;
      enc.finish();
      return { gif: enc.bytes(), frames };
    },
  };
}

// Encodes [start, end) of the recording in file as a GIF. onProgress gets the share of frames done, from 0 to 1.
export async function encodeGif(file: Blob, o: GifOptions, onProgress?: (done: number) => void): Promise<GifResult> {
  const input = new Input({ source: new BlobSource(file), formats: ALL_FORMATS });
  try {
    const track = await input.getPrimaryVideoTrack();
    if (!track) throw new Error("the recording has no video");
    const { width, height } = gifSize(track.displayWidth, track.displayHeight, o.scale);
    const sink = new VideoSampleSink(track);
    const ctx = new OffscreenCanvas(width, height).getContext("2d", { willReadFrequently: true })!;
    const times = gifTimes(o.start, o.end, o.fps);
    if (times.length === 0) throw new Error("the range is empty");

    // One palette for the whole GIF, from frames sampled across the range; index 255 stays free for transparency.
    const samples = new Uint8ClampedArray(width * height * 4 * PALETTE_SAMPLES);
    let at = 0;
    for (let i = 0; i < PALETTE_SAMPLES; i++) {
      const sample = await sink.getSample(times[Math.floor((i * (times.length - 1)) / Math.max(1, PALETTE_SAMPLES - 1))]!);
      if (!sample) continue;
      const data = pixels(ctx, sample);
      samples.set(data, at);
      at += data.length;
    }
    if (at === 0) throw new Error("the recording has no frames in the range");
    const palette = quantize(samples.subarray(0, at), 255);
    const writer = gifWriter(width, height, palette, o.fps);
    let done = 0;
    for await (const sample of sink.samplesAtTimestamps(times)) {
      writer.add(sample ? applyPalette(pixels(ctx, sample), palette) : null);
      onProgress?.(++done / times.length);
    }
    const { gif, frames } = writer.finish();
    if (frames === 0) throw new Error("the recording has no frames in the range");
    return { gif, frames, width, height };
  } finally {
    input.dispose();
  }
}
