// What the editor tells about an export before making it: its size, as desktop Reel's editor does for a video (sizeText in apps/reel/ui/editor.go), and for a GIF a rough estimate from its frames and pixels, with a warning past GIF_WARN_BYTES.
import type { Translate } from "../shared/i18n";

// A GIF estimated larger than this gets a warning before it is exported: big GIFs are slow to make and too large for most places they are pasted.
export const GIF_WARN_BYTES = 50e6;

// What a GIF of screen content takes per pixel, from the M0 spike's 15 s screen-like clip (ARCHITECTURE.md, Chrome extension, 5: 0.6–0.9 MB at 640×360, 15 fps): the first frame, written whole, about half a byte; every later one, which writes only the pixels that changed, took about 0.01 there, doubled here because real pages scroll and play video where the clip moved one block.
const GIF_FIRST_BYTES_PER_PIXEL = 0.5;
const GIF_NEXT_BYTES_PER_PIXEL = 0.02;

// A GIF's size in pixels at scale percent of the recording's, rounded to even numbers as the encoder makes it, at least 2×2.
export function gifSize(width: number, height: number, scale: number): { width: number; height: number } {
  const even = (n: number) => Math.max(2, Math.round((n * scale) / 100 / 2) * 2);
  return { width: even(width), height: even(height) };
}

// The timestamps, in seconds, of a GIF's frames for the range [start, end) at fps.
export function gifTimes(start: number, end: number, fps: number): number[] {
  const times: number[] = [];
  for (let i = 0; start + i / fps < end - 1e-6; i++) times.push(start + i / fps);
  return times;
}

// A GIF's expected size in bytes for frames frames of width×height pixels.
export function estimateGif(width: number, height: number, frames: number): number {
  if (frames <= 0) return 0;
  const pixels = width * height;
  return Math.round(pixels * (GIF_FIRST_BYTES_PER_PIXEL + GIF_NEXT_BYTES_PER_PIXEL * (frames - 1)));
}

// A video export's expected size: the recording's in proportion to the part kept.
export function estimateVideo(bytes: number, kept: number, duration: number): number {
  return duration > 0 ? Math.round((bytes * Math.min(kept, duration)) / duration) : bytes;
}

// n bytes in decimal units, as Finder shows sizes, in t's language: desktop Reel's bytesText.
export function bytesText(t: Translate, n: number): string {
  if (n >= 1e9) return t("sizeGB", { size: n / 1e9 });
  if (n >= 1e6) return t("sizeMB", { size: n / 1e6 });
  if (n >= 1e3) return t("sizeKB", { size: Math.round(n / 1e3) });
  return t("sizeBytes", { size: n });
}
