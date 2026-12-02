// Runs the GIF export off the page's main thread, as the editor will.
import { encodeGif } from "./gif";

self.onmessage = async (e: MessageEvent) => {
  try {
    const { gif, stats } = await encodeGif(e.data.file, e.data.options);
    self.postMessage({ stats, gif }, { transfer: [gif.buffer] });
  } catch (err) {
    self.postMessage({ error: String(err) });
  }
};
