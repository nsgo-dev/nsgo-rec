// The recording's writer, a dedicated worker the offscreen document starts: only a worker can open a FileSystemSyncAccessHandle, which writes in place, so every chunk flushed is in the file itself when the browser crashes (a FileSystemWritableFileStream keeps everything in a swap file until close(); ARCHITECTURE.md, Chrome extension, 4).
import type { WriterReply, WriterRequest } from "./opfs";

// The DOM lib the extension is typechecked with has no worker-only OPFS types.
type SyncAccessHandle = { write(data: Uint8Array, options: { at: number }): number; flush(): void; getSize(): number; truncate(size: number): void; close(): void };

let handle: SyncAccessHandle | null = null;

async function run(req: WriterRequest): Promise<void> {
  switch (req.op) {
    case "open": {
      const root = await navigator.storage.getDirectory();
      const dir = await root.getDirectoryHandle(req.dir, { create: true });
      const file = await dir.getFileHandle(req.name, { create: true });
      handle = await (file as unknown as { createSyncAccessHandle(): Promise<SyncAccessHandle> }).createSyncAccessHandle();
      handle.truncate(0);
      return;
    }
    case "write": {
      if (!handle) throw new Error("the recording file is not open");
      const data = new Uint8Array(req.buffer);
      // write() may write less than asked when the disk fills up; what it did write stays, and the rest is an error.
      const wrote = handle.write(data, { at: handle.getSize() });
      handle.flush();
      if (wrote !== data.byteLength) throw new Error(`wrote ${wrote} of ${data.byteLength} bytes`);
      return;
    }
    case "close":
      handle?.close();
      handle = null;
      return;
  }
}

self.onmessage = async (e: MessageEvent<WriterRequest>) => {
  let reply: WriterReply;
  try {
    await run(e.data);
    reply = { id: e.data.id };
  } catch (err) {
    reply = { id: e.data.id, error: err instanceof Error ? `${err.name}: ${err.message}` : String(err) };
  }
  self.postMessage(reply);
};
