// Opens the streams a recording captures, in the offscreen document (ARCHITECTURE.md, Chrome extension, 1–3).
import type { TabSize } from "../shared/messages";

// The longest edge a tab is recorded at: a tab larger than this in device pixels is scaled down to it.
export const TAB_MAX_EDGE = 3840;
// The longest edge of the smallest bound: a tab smaller than this in device pixels is scaled up to it.
const TAB_MIN_EDGE = 320;

export type TabVideoBounds = { minWidth: number; minHeight: number; maxWidth: number; maxHeight: number };

// The aspect at longEdge pixels on its longer side, in whole pixels. Not rounded to even: a maximum a pixel off the tab's aspect would make Chrome pad the tab with a black row or column.
function atLongEdge(aspect: number, longEdge: number): TabSize {
  const px = (n: number) => Math.max(2, Math.round(n));
  return aspect >= 1 ? { width: px(longEdge), height: px(longEdge / aspect) } : { width: px(longEdge * aspect), height: px(longEdge) };
}

// Chromium's approximation of an aspect ratio when it picks how a tab capture may change size: 100 * width / height in integers (SelectResolutionPolicyFromCandidates in third_party/blink/renderer/modules/mediastream/media_stream_constraints_util_video_content.cc).
function approxAspect(s: TabSize): number {
  return Math.floor((100 * s.width) / s.height);
}

// The size constraints that make Chrome record a tab at its own aspect and in its own device pixels. Without them Chrome records a tab at a fixed size, the largest screen's in device pixels (2880×1800 when it cannot tell), and letterboxes a tab of any other aspect with black bars (MediaStreamUtils::GetScreenSize and the FIXED_RESOLUTION default for GUM_TAB_VIDEO_CAPTURE in media_stream_constraints_util_video_content.cc). A minimum and a maximum of the same approximate aspect select FIXED_ASPECT_RATIO instead, and Chrome renders the tab at up to twice its scale to fill the maximum (WebContentsAutoScaler), so the maximum is the tab's size in device pixels, tab (CSS pixels, from tabs.get) times scale (devicePixelRatio), up to TAB_MAX_EDGE; the minimum is the smallest size from TAB_MIN_EDGE up whose approximate aspect equals the maximum's.
export function tabVideoBounds(tab: TabSize, scale: number): TabVideoBounds {
  const aspect = tab.width / tab.height;
  const longEdge = Math.min(TAB_MAX_EDGE, Math.max(tab.width, tab.height) * scale);
  const max = atLongEdge(aspect, longEdge);
  let min = max;
  for (let edge = TAB_MIN_EDGE; edge < Math.max(max.width, max.height); edge += 2) {
    const s = atLongEdge(aspect, edge);
    if (approxAspect(s) === approxAspect(max)) {
      min = s;
      break;
    }
  }
  return { minWidth: min.width, minHeight: min.height, maxWidth: max.width, maxHeight: max.height };
}

// The tab whose stream ID the worker got from tabCapture.getMediaStreamId; the ID is single use and expires within seconds. size is the tab's, from tabs.get, recorded at this document's devicePixelRatio, the screen's; without it Chrome letterboxes the tab into the screen's size.
export function captureTab(streamId: string, audio: boolean, size?: TabSize): Promise<MediaStream> {
  const source = { chromeMediaSource: "tab", chromeMediaSourceId: streamId };
  const video = { mandatory: size ? { ...source, ...tabVideoBounds(size, devicePixelRatio) } : source };
  return navigator.mediaDevices.getUserMedia({ video, audio: audio ? { mandatory: source } : false } as MediaStreamConstraints);
}

// A window or screen through Chrome's own picker. The picker opens on its tab pane unless displaySurface hints the pane the user asked for. Whether a system sound track comes back depends on the platform and on the picker's "Share audio".
export function captureDisplay(source: "window" | "screen", audio: boolean): Promise<MediaStream> {
  return navigator.mediaDevices.getDisplayMedia({ video: { displaySurface: source === "window" ? "window" : "monitor" }, audio } as DisplayMediaStreamOptions);
}

// The microphone, or null when it is not available: the extension holds no permission yet (the offscreen document cannot ask; the permission page does), the user blocked it, or there is no device. The recording goes on without it.
export async function captureMic(): Promise<MediaStream | null> {
  try {
    return await navigator.mediaDevices.getUserMedia({ audio: true });
  } catch {
    return null;
  }
}
