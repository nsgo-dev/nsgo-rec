// Runs the GIF export off the editor's main thread, so the page stays responsive; the editor cancels it by terminating the worker.
import { encodeGif, type GifOptions } from "./gif";

export type GifRequest = { file: Blob; options: GifOptions };
export type GifReply =
  | { type: "progress"; done: number }
  | { type: "done"; gif: Uint8Array; frames: number; width: number; height: number }
  | { type: "error"; error: string };

const post = (reply: GifReply, transfer: Transferable[] = []) => self.postMessage(reply, { transfer });

self.onmessage = async (e: MessageEvent<GifRequest>) => {
  try {
    let last = 0;
    const result = await encodeGif(e.data.file, e.data.options, (done) => {
      // At most a hundred progress messages.
      if (done - last >= 0.01 || done === 1) post({ type: "progress", done }), (last = done);
    });
    post({ type: "done", ...result }, [result.gif.buffer]);
  } catch (err) {
    post({ type: "error", error: err instanceof Error ? `${err.name}: ${err.message}` : String(err) });
  }
};
