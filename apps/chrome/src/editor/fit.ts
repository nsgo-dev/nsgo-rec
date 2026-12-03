// Where a frame goes in an export of one size. A tab recording changes size when its page does (a resized window) and when Chrome lowers the capture's resolution under load, but an MP4 or a GIF has one size, the recording's first. A frame of that shape, to within SAME_SHAPE (Chrome rounds the sizes it scales to, so a frame it scaled down is a pixel or two off the first's shape), fills it; a frame of another shape is scaled to fit inside it whole and centered, rather than stretched or cropped.
export type Size = { width: number; height: number };
export type Rect = { x: number; y: number; width: number; height: number };

// How far apart two aspect ratios may be and still count as one shape: stretching by 1 % does not show, a black line on an edge does.
const SAME_SHAPE = 0.01;

// The rectangle of an out-sized frame that a src-sized frame is drawn into, in whole pixels.
export function fitRect(src: Size, out: Size): Rect {
  if (Math.abs((src.width / src.height) / (out.width / out.height) - 1) < SAME_SHAPE) return { x: 0, y: 0, width: out.width, height: out.height };
  const scale = Math.min(out.width / src.width, out.height / src.height);
  const width = Math.round(src.width * scale);
  const height = Math.round(src.height * scale);
  return { x: Math.floor((out.width - width) / 2), y: Math.floor((out.height - height) / 2), width, height };
}

// Draws image, src-sized, into ctx's out-sized canvas at fitRect; what the frame does not cover is black.
export function drawFitted(ctx: OffscreenCanvasRenderingContext2D, image: CanvasImageSource, src: Size, out: Size): void {
  const r = fitRect(src, out);
  if (r.width !== out.width || r.height !== out.height) {
    ctx.fillStyle = "#000";
    ctx.fillRect(0, 0, out.width, out.height);
  }
  ctx.drawImage(image, r.x, r.y, r.width, r.height);
}
