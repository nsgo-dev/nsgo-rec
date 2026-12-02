// Mixes a recording's sound into one track with WebAudio, since Chrome's MediaRecorder records only one audio track: the captured tab's or system's sound and the microphone. A captured tab is muted for the user until its sound is played back, so a tab's sound also goes to the speakers; a window's or screen's does not, as the system still plays it and playing it again would echo.

export type Mix = {
  // The mixed track, or null when there is no sound to record.
  track: MediaStreamTrack | null;
  close(): Promise<void>;
};

export type MixInput = {
  // The captured stream; its audio tracks, if any, are mixed in.
  captured: MediaStream;
  // Play the captured sound back to the user: true for a tab.
  playback: boolean;
  mic: MediaStream | null;
};

export function mix({ captured, playback, mic }: MixInput): Mix {
  const inputs = [captured, mic].filter((s): s is MediaStream => s !== null && s.getAudioTracks().length > 0);
  if (inputs.length === 0) return { track: null, close: async () => undefined };
  const ctx = new AudioContext();
  const out = ctx.createMediaStreamDestination();
  for (const stream of inputs) {
    const source = ctx.createMediaStreamSource(new MediaStream(stream.getAudioTracks()));
    source.connect(out);
    if (stream === captured && playback) source.connect(ctx.destination);
  }
  return { track: out.stream.getAudioTracks()[0] ?? null, close: () => ctx.close() };
}
