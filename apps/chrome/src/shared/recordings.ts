// The recordings the extension keeps in its origin private file system (OPFS): recordings/<id>.webm, which the offscreen document's writer appends to one flushed chunk a second, and recordings/<id>.json, its Meta. A recording whose Meta still says "recording" while no recording runs was cut off by a crash; its file holds every chunk written before it, and the popup offers to recover it. What is older than a day goes, as desktop Reel's output.StaleAge, and so does a discarded recording once its Undo window has passed.
import { defaultTitle } from "./naming";
import type { Source } from "./settings";
import { UNDO_MS } from "./state";

export const DIR = "recordings";

// How old a recording's newest file must be for cleanup to delete it, as desktop Reel's output.StaleAge.
export const STALE_MS = 24 * 60 * 60 * 1000;

export type Meta = {
  id: string;
  // When recording started (after the countdown), in milliseconds since the epoch.
  createdAt: number;
  source: Source;
  mimeType: string;
  // recording: being written, or cut off if no recording runs; done: stopped normally or recovered; discarded: deleted once discardedAt + UNDO_MS has passed.
  state: "recording" | "done" | "discarded";
  durationMs?: number;
  discardedAt?: number;
  // Set when the popup recovered the recording after a crash.
  recovered?: boolean;
  // The first write error, if one happened: the file is cut short there.
  error?: string;
  // The title the user gave it in the editor, which names its saved files; the default title when unset.
  name?: string;
};

// How many kept recordings the popup lists under Recent.
export const RECENT = 3;

// A recording's files as found in the directory: its Meta when readable, the WebM's size, and the newest file's modification time. metaUnreadable is set when its Meta file is there but could not be read (another page was replacing it, which makes a File taken before invalid), so nothing is known of its state: it is neither offered for recovery nor cleaned up until a later listing reads it.
export type Entry = { id: string; meta?: Meta; metaUnreadable?: boolean; size: number; lastModified: number };

// A new recording's id, which sorts by time: the start in milliseconds and a random suffix.
export function newId(now = Date.now()): string {
  const suffix = crypto.getRandomValues(new Uint8Array(3)).reduce((s, b) => s + b.toString(16).padStart(2, "0"), "");
  return `${now}-${suffix}`;
}

export function webmName(id: string): string {
  return `${id}.webm`;
}

export async function recordingsDir(): Promise<FileSystemDirectoryHandle> {
  const root = await navigator.storage.getDirectory();
  return root.getDirectoryHandle(DIR, { create: true });
}

// Every recording in the directory, newest first. A file's id is its name up to the first dot, so Chrome's swap files (<id>.json.crswap) count with their recording.
export async function list(from?: FileSystemDirectoryHandle): Promise<Entry[]> {
  const dir = from ?? (await recordingsDir());
  const byId = new Map<string, Entry>();
  for await (const [name, handle] of dir as unknown as AsyncIterable<[string, FileSystemHandle]>) {
    if (handle.kind !== "file") continue;
    const id = name.split(".")[0]!;
    // A file can go while the directory is read: Chrome's swap file (<name>.crswap) when another page closes its writable, or a recording cleaned up by another page.
    const file = await (handle as FileSystemFileHandle).getFile().catch(() => null);
    if (!file) continue;
    const entry = byId.get(id) ?? { id, size: 0, lastModified: 0 };
    entry.lastModified = Math.max(entry.lastModified, file.lastModified);
    if (name === webmName(id)) entry.size = file.size;
    else if (name === `${id}.json`) {
      // A Meta rewritten while it is read (the editor stores a title, the popup discards) fails the read of the File taken before; it is read once more from a fresh handle.
      const text = await file.text().catch(() => dir.getFileHandle(name).then((h) => h.getFile().then((f) => f.text())).catch(() => null));
      if (text === null) entry.metaUnreadable = true;
      else entry.meta = parseMeta(text);
    }
    byId.set(id, entry);
  }
  return [...byId.values()].sort((a, b) => b.id.localeCompare(a.id));
}

function parseMeta(text: string): Meta | undefined {
  try {
    const m = JSON.parse(text) as Meta;
    return m && typeof m.id === "string" && typeof m.state === "string" ? m : undefined;
  } catch {
    return undefined;
  }
}

export async function readMeta(id: string): Promise<Meta | undefined> {
  const dir = await recordingsDir();
  const handle = await dir.getFileHandle(`${id}.json`).catch(() => undefined);
  return handle ? parseMeta(await (await handle.getFile()).text()) : undefined;
}

export async function writeMeta(meta: Meta): Promise<void> {
  const dir = await recordingsDir();
  const writable = await (await dir.getFileHandle(`${meta.id}.json`, { create: true })).createWritable();
  await writable.write(JSON.stringify(meta));
  await writable.close();
}

// Changes a recording's Meta; a recording without a readable one (cut off before it was written) gets one from the file.
export async function updateMeta(id: string, change: Partial<Meta>): Promise<Meta> {
  const old = (await readMeta(id)) ?? { id, createdAt: Number(id.split("-")[0]) || Date.now(), source: "tab", mimeType: "video/webm", state: "recording" };
  const meta: Meta = { ...old, ...change, id };
  await writeMeta(meta);
  return meta;
}

// Deletes every file of a recording.
export async function remove(id: string): Promise<void> {
  const dir = await recordingsDir();
  const names: string[] = [];
  for await (const name of (dir as unknown as { keys(): AsyncIterable<string> }).keys()) if (name.split(".")[0] === id) names.push(name);
  for (const name of names) await dir.removeEntry(name).catch(() => undefined);
}

// Recordings cut off by a crash, newest first: still "recording" (or without a Meta, though not one that could not be read) while not the one running, and holding at least one chunk.
export function recoverable(entries: readonly Entry[], active?: string): Entry[] {
  return entries.filter((e) => e.id !== active && !e.metaUnreadable && e.size > 0 && (e.meta === undefined || e.meta.state === "recording"));
}

// What the popup shows of a cut-off recording's length: from its start to the last chunk written, or the length noted when it was discarded, since rewriting its Meta moves its last modification.
export function interruptedMs(e: Entry): number {
  if (e.meta?.durationMs !== undefined) return e.meta.durationMs;
  const start = e.meta?.createdAt ?? Number(e.id.split("-")[0]);
  return Number.isFinite(start) ? Math.max(0, e.lastModified - start) : 0;
}

// The kept recordings the popup lists, newest first: done, with a file, and not the one running.
export function recent(entries: readonly Entry[], active?: string): Entry[] {
  return entries.filter((e) => e.id !== active && e.size > 0 && e.meta?.state === "done").slice(0, RECENT);
}

// When a recording started: its Meta's, else the time in its id.
export function createdAt(e: Pick<Entry, "id" | "meta">): number {
  return e.meta?.createdAt ?? (Number(e.id.split("-")[0]) || 0);
}

// A recording's title: the one the user gave it, else "Recording <date> at <time>" for its start.
export function title(e: Pick<Entry, "id" | "meta">): string {
  return e.meta?.name || defaultTitle(new Date(createdAt(e)));
}

// The recordings to delete at `now`: the stale, and the discarded whose Undo window has passed; never the active one, nor one whose Meta could not be read.
export function toClean(entries: readonly Entry[], now: number, active?: string): string[] {
  return entries
    .filter((e) => e.id !== active && !e.metaUnreadable)
    .filter((e) => now - e.lastModified > STALE_MS || (e.meta?.state === "discarded" && now - (e.meta.discardedAt ?? 0) >= UNDO_MS))
    .map((e) => e.id);
}

// Deletes what toClean picks and returns the ids deleted.
export async function cleanup(now = Date.now(), active?: string): Promise<string[]> {
  const ids = toClean(await list(), now, active);
  for (const id of ids) await remove(id);
  return ids;
}

// The editor page, which the build emits from src/editor/index.html.
export const EDITOR_PAGE = "src/editor/index.html";

// Opens the editor for recording id in a new tab.
export async function openEditor(id: string): Promise<void> {
  await chrome.tabs.create({ url: chrome.runtime.getURL(`${EDITOR_PAGE}?id=${encodeURIComponent(id)}`) });
}
