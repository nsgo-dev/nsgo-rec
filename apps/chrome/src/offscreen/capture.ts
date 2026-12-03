// Opens the streams a recording captures, in the offscreen document (ARCHITECTURE.md, Chrome extension, 1–3).
import type { TabSize } from "../shared/messages";

// The longest edge a tab is recorded at: a page larger than this in device pixels is scaled down to it.
export const TAB_MAX_EDGE = 3840;

export type TabVideoBounds = { minWidth: number; minHeight: number; maxWidth: number; maxHeight: number };

// Chromium's approximation of an aspect ratio when it picks how a tab capture may change size: 100 * width / height in integers (SelectResolutionPolicyFromCandidates in third_party/blink/renderer/modules/mediastream/media_stream_constraints_util_video_content.cc).
function approxAspect(width: number, height: number): number {
  return Math.floor((100 * width) / height);
}

// The size constraints that make Chrome record a tab's page as it is drawn, in its own aspect and its own device pixels, however that differs from the tab's size (tab, in CSS pixels from tabs.get: the size of the tab's view, while the page in it can be drawn smaller, by DevTools' device emulation for one) and however it changes while it is recorded.
//
// Without constraints Chrome records a tab at the screen's size with FIXED_RESOLUTION and letterboxes a page of any other aspect; bounds of one aspect select FIXED_ASPECT_RATIO, which letterboxes a page of any other aspect than the bounds'. A minimum and a maximum of different approximate aspects select ANY_WITHIN_LIMIT instead, whose frames take the page's own size, scaled down to fit the maximum when it is larger, and follow it when it changes; Chrome does not pad them (VideoCaptureOracle and CaptureResolutionChooser in media/capture/content, GetContentRectangle in FrameSinkVideoCapturerImpl). The minimum is the smallest Chromium takes, 2×2, or 4×2 where the maximum is square.
//
// The maximum is the tab's size in device pixels (tab times scale, devicePixelRatio), each side up to TAB_MAX_EDGE and rounded up to even, as Chrome rounds the maximum down to even (VideoCaptureParams::SuggestConstraints). It is a ceiling, not the frame's size, but it cannot be much larger than the page: Chrome renders a captured page at up to twice its scale to fill the maximum when the page is more than an eighth smaller than it on both sides (WebContentsAutoScaler), so a maximum of TAB_MAX_EDGE on both sides records a 1600×713 page at 3200×1426. Without tab (a tab tabs.get gives no size) the maximum is TAB_MAX_EDGE on both sides.
export function tabVideoBounds(tab: TabSize | undefined, scale: number): TabVideoBounds {
  const side = (css: number) => Math.min(TAB_MAX_EDGE, Math.max(4, Math.ceil((css * scale) / 2) * 2));
  const maxWidth = tab ? side(tab.width) : TAB_MAX_EDGE;
  const maxHeight = tab ? side(tab.height) : TAB_MAX_EDGE;
  const minWidth = approxAspect(2, 2) === approxAspect(maxWidth, maxHeight) ? 4 : 2;
  return { minWidth, minHeight: 2, maxWidth, maxHeight };
}

// The tab whose stream ID the worker got from tabCapture.getMediaStreamId; the ID is single use and expires within seconds. tab is the tab's size from tabs.get, which bounds the recording's size at this document's devicePixelRatio, the screen's.
export function captureTab(streamId: string, audio: boolean, tab?: TabSize): Promise<MediaStream> {
  const source = { chromeMediaSource: "tab", chromeMediaSourceId: streamId };
  const video = { mandatory: { ...source, ...tabVideoBounds(tab, devicePixelRatio) } };
  return navigator.mediaDevices.getUserMedia({ video, audio: audio ? { mandatory: source } : false } as MediaStreamConstraints);
}

// A window or screen through Chrome's own picker. The picker opens on its tab pane unless displaySurface hints the pane the user asked for. Whether a system sound track comes back depends on the platform and on the picker's "Share audio".
//
// The hint only picks the pane the picker opens on: its tab pane stays one click away, and it is the only pane that works while the system's screen recording permission is off. A tab shared there is refused with a WrongSurfaceError, which the popup words (errorSurface), rather than recorded as though it were the window or screen asked for. A window shared for screen, or a screen for window, is recorded as shared.
export async function captureDisplay(source: "window" | "screen", audio: boolean): Promise<MediaStream> {
  const stream = await navigator.mediaDevices.getDisplayMedia({ video: { displaySurface: source === "window" ? "window" : "monitor" }, audio } as DisplayMediaStreamOptions);
  if (sharedSurface(stream) === "browser") {
    for (const track of stream.getTracks()) track.stop();
    throw new WrongSurfaceError(`a tab was shared for ${source}`);
  }
  return stream;
}

// What the user shared in Chrome's picker: "browser" (a tab), "window" or "monitor".
export function sharedSurface(stream: MediaStream): string | undefined {
  return (stream.getVideoTracks()[0]?.getSettings() as MediaTrackSettings & { displaySurface?: string }).displaySurface;
}

export class WrongSurfaceError extends Error {
  name = "WrongSurfaceError";
}

// The microphone, or null when it is not available: the extension holds no permission yet (the offscreen document cannot ask; the permission page does), the user blocked it, or there is no device. The recording goes on without it.
export async function captureMic(): Promise<MediaStream | null> {
  try {
    return await navigator.mediaDevices.getUserMedia({ audio: true });
  } catch {
    return null;
  }
}
