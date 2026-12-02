// Appends recording chunks in place through a FileSystemSyncAccessHandle and flushes each one, so what was written survives a crash without a close().

// The DOM lib the extension is typechecked with has no worker-only OPFS types.
type SyncAccessHandle = { write(data: Uint8Array, options: { at: number }): number; flush(): void; getSize(): number; truncate(size: number): void; close(): void };

let handle: SyncAccessHandle | null = null;

self.onmessage = async (e: MessageEvent) => {
  const { id, op } = e.data;
  try {
    if (op === "open") {
      const root = await navigator.storage.getDirectory();
      const dir = await root.getDirectoryHandle("recordings", { create: true });
      const file = await dir.getFileHandle(`${e.data.name}.webm`, { create: true });
      handle = await (file as unknown as { createSyncAccessHandle(): Promise<SyncAccessHandle> }).createSyncAccessHandle();
      handle.truncate(0);
    } else if (op === "write") {
      const h = handle!;
      h.write(new Uint8Array(e.data.buffer), { at: h.getSize() });
      h.flush();
    } else if (op === "close") {
      handle?.close();
      handle = null;
    }
    self.postMessage({ id });
  } catch (err) {
    self.postMessage({ id, error: String(err) });
  }
};
