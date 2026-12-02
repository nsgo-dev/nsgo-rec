// Opens the streams a recording captures, in the offscreen document (ARCHITECTURE.md, Chrome extension, 1–3).

// The tab whose stream ID the worker got from tabCapture.getMediaStreamId; the ID is single use and expires within seconds.
export function captureTab(streamId: string, audio: boolean): Promise<MediaStream> {
  const constraint = { mandatory: { chromeMediaSource: "tab", chromeMediaSourceId: streamId } };
  return navigator.mediaDevices.getUserMedia({ video: constraint, audio: audio ? constraint : false } as MediaStreamConstraints);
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
