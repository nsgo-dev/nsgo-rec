// Messages between the spike's contexts. The real extension keeps the same shape in src/shared/messages.ts.

export type Writer = "writable" | "sync";

export type OffscreenRequest =
  | { type: "start-tab"; streamId: string; writer: Writer; name: string }
  | { type: "start-display"; name: string; waitMs: number }
  | { type: "start-desktop"; streamId: string; audio: boolean; name: string }
  | { type: "mic"; waitMs: number }
  | { type: "stop" };

export type ProbeResult = { ok: boolean; error?: string; [key: string]: unknown };

export type Tick = { name: string; chunks: number; bytes: number; elapsedMs: number };
