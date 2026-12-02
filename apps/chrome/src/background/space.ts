// The free space a recording needs before it starts (ARCHITECTURE.md, Chrome extension, 4): with unlimitedStorage, navigator.storage.estimate() reports the disk's real free space as quota less usage.

// A few minutes of a high-bitrate recording; less than this and the recording would soon fail to write.
export const MIN_FREE_BYTES = 256 * 2 ** 20;

export function enoughSpace(estimate: StorageEstimate): boolean {
  return (estimate.quota ?? 0) - (estimate.usage ?? 0) >= MIN_FREE_BYTES;
}

export async function hasSpace(): Promise<boolean> {
  return enoughSpace(await navigator.storage.estimate());
}
