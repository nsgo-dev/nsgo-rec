// The offscreen document's side of the recording writer (opfs.worker.ts): a Sink that appends each chunk to recordings/<id>.webm through the worker and resolves once it is flushed.
import { DIR, webmName } from "../shared/recordings";

type Op = { op: "open"; dir: string; name: string } | { op: "write"; buffer: ArrayBuffer } | { op: "close" };

export type WriterRequest = Op & { id: number };

export type WriterReply = { id: number; error?: string };

export type Sink = { write(chunk: Blob): Promise<void>; close(): Promise<void> };

export async function openSink(id: string): Promise<Sink> {
  const worker = new Worker(new URL("./opfs.worker.ts", import.meta.url), { type: "module" });
  const waiting = new Map<number, { resolve(): void; reject(e: Error): void }>();
  let seq = 0;
  worker.onmessage = (e: MessageEvent<WriterReply>) => {
    const w = waiting.get(e.data.id);
    waiting.delete(e.data.id);
    if (e.data.error) w?.reject(new Error(e.data.error));
    else w?.resolve();
  };
  const call = (req: Op, transfer: Transferable[] = []) =>
    new Promise<void>((resolve, reject) => {
      const n = ++seq;
      waiting.set(n, { resolve, reject });
      worker.postMessage({ ...req, id: n }, transfer);
    });
  try {
    await call({ op: "open", dir: DIR, name: webmName(id) });
  } catch (e) {
    worker.terminate();
    throw e;
  }
  return {
    write: async (chunk) => {
      const buffer = await chunk.arrayBuffer();
      await call({ op: "write", buffer }, [buffer]);
    },
    close: async () => {
      try {
        await call({ op: "close" });
      } finally {
        worker.terminate();
      }
    },
  };
}
