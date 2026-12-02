// The GIF path the editor will use: Mediabunny's CanvasSink gives frames by timestamp, gifenc builds one global palette from sampled frames, and every later frame writes only the pixels that changed. gifenc's writeFrame has no frame offset, so an unchanged pixel becomes the transparent index over the previous frame (dispose 1) instead of a cropped rectangle; LZW compresses those runs to almost nothing.

import { ALL_FORMATS, BlobSource, CanvasSink, Input } from "mediabunny";
import { GIFEncoder, applyPalette, quantize } from "gifenc";

export type GifOptions = { fps: number; scale: number; start: number; end: number };
export type GifStats = { frames: number; width: number; height: number; bytes: number; ms: number; paletteMs: number };

export const TRANSPARENT = 255;
const PALETTE_SAMPLES = 8;

function pixels(canvas: HTMLCanvasElement | OffscreenCanvas): Uint8ClampedArray {
  const ctx = canvas.getContext("2d", { willReadFrequently: true }) as CanvasRenderingContext2D | OffscreenCanvasRenderingContext2D;
  return ctx.getImageData(0, 0, canvas.width, canvas.height).data;
}

// The pixels of `index` that differ from `prev`, with every other pixel transparent, to draw over the previous frame.
export function delta(index: Uint8Array, prev: Uint8Array): Uint8Array {
  const out = new Uint8Array(index.length);
  for (let i = 0; i < index.length; i++) out[i] = index[i] === prev[i] ? TRANSPARENT : index[i]!;
  return out;
}

// GIF delays are whole centiseconds, so 1000 / fps rounded per frame drifts (70 ms a frame at 15 fps plays 15 s as 15.75 s); rounding the cumulative timestamps instead spreads the error so the frames always add up to the clip's length.
export function frameDelay(i: number, fps: number): number {
  return (Math.round(((i + 1) * 100) / fps) - Math.round((i * 100) / fps)) * 10;
}

export async function encodeGif(file: Blob, o: GifOptions, onFrame?: (n: number) => void): Promise<{ gif: Uint8Array; stats: GifStats }> {
  const t0 = performance.now();
  const input = new Input({ source: new BlobSource(file), formats: ALL_FORMATS });
  const track = await input.getPrimaryVideoTrack();
  if (!track) throw new Error("no video track");
  const width = Math.max(2, Math.round((track.displayWidth * o.scale) / 2) * 2);
  const height = Math.max(2, Math.round((track.displayHeight * o.scale) / 2) * 2);
  const sink = new CanvasSink(track, { width, height, fit: "fill", poolSize: 1 });
  const times: number[] = [];
  for (let i = 0; o.start + i / o.fps < o.end; i++) times.push(o.start + i / o.fps);

  // One palette for the whole GIF, from frames sampled across the range; index 255 stays free for transparency.
  const samples = new Uint8ClampedArray(width * height * 4 * PALETTE_SAMPLES);
  let at = 0;
  for (let i = 0; i < PALETTE_SAMPLES; i++) {
    const wrapped = await sink.getCanvas(times[Math.floor((i * (times.length - 1)) / Math.max(1, PALETTE_SAMPLES - 1))] ?? o.start);
    if (!wrapped) continue;
    const data = pixels(wrapped.canvas);
    samples.set(data, at);
    at += data.length;
  }
  const palette = quantize(samples.subarray(0, at), 255);
  const full = [...palette];
  while (full.length < 256) full.push([0, 0, 0]);
  const paletteMs = performance.now() - t0;

  const enc = GIFEncoder({ initialCapacity: 1 << 20 });
  let prev: Uint8Array | null = null;
  let frames = 0;
  for await (const wrapped of sink.canvasesAtTimestamps(times)) {
    if (!wrapped) continue;
    const index = applyPalette(pixels(wrapped.canvas), palette);
    const delay = frameDelay(frames, o.fps);
    if (prev === null) {
      enc.writeFrame(index, width, height, { palette: full, delay, repeat: 0 });
    } else {
      enc.writeFrame(delta(index, prev), width, height, { delay, transparent: true, transparentIndex: TRANSPARENT, dispose: 1 });
    }
    prev = index;
    frames++;
    onFrame?.(frames);
  }
  enc.finish();
  const gif = enc.bytes();
  return { gif, stats: { frames, width, height, bytes: gif.length, ms: Math.round(performance.now() - t0), paletteMs: Math.round(paletteMs) } };
}
