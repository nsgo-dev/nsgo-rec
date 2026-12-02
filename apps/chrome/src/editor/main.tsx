// The editor page, editor.html?id=<recording id>: the worker opens it when a recording is kept, and the popup from its recent list and when it recovers a recording. It previews the recording from OPFS, trims it, names it, exports it (export.ts, gif.worker.ts) and saves the export to Downloads/Reel with chrome.downloads, which takes a blob URL only a page can make.
import { StrictMode, useEffect, useMemo, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import "../ui/app.css";
import { classify, ERROR_KEYS } from "../shared/errors";
import { loadTranslator, type Translate } from "../shared/i18n";
import { fileName } from "../shared/naming";
import { createdAt, readMeta, recordingsDir, updateMeta, webmName, type Meta } from "../shared/recordings";
import { loadSettings, type Format } from "../shared/settings";
import { Editor, type EditorActions } from "./Editor";
import { bytesText, estimateGif, estimateVideo, GIF_WARN_BYTES, gifSize, gifTimes } from "./estimate";
import { Cancelled, codecsFor, EXTENSIONS, exportGif, exportVideo, probe as probeFile, removeExport, type Codecs, type ExportJob, type Probe } from "./export";
import type { Range } from "./trim";

// The folder under Downloads that saved recordings go to, as desktop Reel's save directory is named.
const FOLDER = "Reel";

function describe(e: unknown): string {
  return e instanceof Error ? `${e.name}: ${e.message}` : String(e);
}

// An export or save that failed: a full disk or a missing encoder in words of their own, anything else with the browser's message after key's.
function failure(key: "errorExport" | "errorSave", e: unknown): string {
  const kind = classify(describe(e));
  return kind === "diskFull" || kind === "encoder" ? t(ERROR_KEYS[kind]) : t(key, { detail: describe(e) });
}

const id = new URLSearchParams(location.search).get("id") ?? "";
const settings = await loadSettings();
const { lang, t } = await loadTranslator(settings.language);
document.documentElement.lang = lang;
document.title = t("appName");

type Loaded = { meta: Meta | undefined; file: File; probe: Probe; codecs: Record<"webm" | "mp4", Codecs | null> };

async function load(): Promise<Loaded | { missing: true } | { error: string }> {
  const handle = id ? await (await recordingsDir()).getFileHandle(webmName(id)).catch(() => null) : null;
  if (!handle) return { missing: true };
  try {
    const file = await handle.getFile();
    let meta = await readMeta(id);
    const probe = await probeFile(file);
    // The length the popup's Recent list shows, from the file rather than the clock: a recovered recording has none, and the frames written can end before Stop.
    const durationMs = Math.round(probe.duration * 1000);
    if (meta && meta.durationMs !== durationMs) meta = await updateMeta(id, { durationMs });
    const [webm, mp4] = await Promise.all([codecsFor("webm", probe), codecsFor("mp4", probe)]);
    return { meta, file, probe, codecs: { webm, mp4 } };
  } catch (e) {
    return { error: t("errorOpen", { detail: describe(e) }) };
  }
}

const loaded = await load();

// The export a choice of format, range and GIF options makes, so a second save of the same reuses the file.
function exportKey(format: Format, range: Range, fps: number, scale: number): string {
  return JSON.stringify(format === "gif" ? [format, range.start, range.end, fps, scale] : [format, range.start, range.end]);
}

// The folder a finished download is in, from its full path.
function folderOf(path: string): string {
  const parts = path.split(/[\\/]/);
  return parts[parts.length - 2] ?? FOLDER;
}

function App({ meta, file, probe, codecs }: Loaded) {
  const at = useMemo(() => new Date(createdAt({ id, meta })), []);
  const defaultName = fileName("", at, "");
  const [name, setName] = useState(meta?.name ?? "");
  const [range, setRange] = useState<Range>({ start: 0, end: probe.duration });
  const [position, setPosition] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [format, setFormat] = useState<Format>(settings.format);
  const [gifFPS, setGifFPS] = useState(settings.gifFPS);
  const [gifScale, setGifScale] = useState(settings.gifScale);
  const [progress, setProgress] = useState<number | null>(null);
  const [saved, setSaved] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const src = useMemo(() => URL.createObjectURL(file), []);
  const video = useRef<HTMLVideoElement>(null);
  const job = useRef<ExportJob | null>(null);
  // The last export of each format, reused while its choices stay the same.
  const made = useRef(new Map<Format, { key: string; name: string; file: File }>());
  // The downloads under way, with the blob URL each reads from, revoked once it ended, and the export file it reads.
  const downloading = useRef(new Map<number, { url: string; name: string }>());
  // Exports a newer one of their format replaced, deleted once no download reads them.
  const retired = useRef(new Set<string>());
  const sweep = () => {
    const reading = new Set([...downloading.current.values()].map((d) => d.name));
    for (const name of retired.current) {
      if (reading.has(name)) continue;
      retired.current.delete(name);
      void removeExport(name);
    }
  };
  const lastSaved = useRef<number | null>(null);
  // The title stored with the recording, so a blur that changed nothing does not rewrite its Meta while the popup may be reading it.
  const storedName = useRef(meta?.name);

  useEffect(() => {
    document.title = name.trim() || defaultName;
  }, [name]);

  // A finished download shows where it went; a failed one says why, except when the user cancelled Save As. It is checked when Chrome reports a change and once the download started, in case it ended before its id was known.
  const settle = async (downloadId: number) => {
    const d = downloading.current.get(downloadId);
    const [item] = await chrome.downloads.search({ id: downloadId });
    if (d === undefined || !item || item.state === "in_progress" || !downloading.current.delete(downloadId)) return;
    URL.revokeObjectURL(d.url);
    sweep();
    if (item.state === "complete") {
      lastSaved.current = downloadId;
      setSaved(folderOf(item.filename));
    } else if (item.error === "FILE_NO_SPACE") setError(t("errorDiskFull"));
    else if (item.error !== "USER_CANCELED") setError(t("errorSave", { detail: item.error ?? "interrupted" }));
  };
  useEffect(() => {
    const onChanged = (delta: chrome.downloads.DownloadDelta) => void (delta.state && settle(delta.id));
    chrome.downloads.onChanged.addListener(onChanged);
    return () => chrome.downloads.onChanged.removeListener(onChanged);
  }, []);

  // While playing, the playhead follows the preview, which stops at the end of the range.
  useEffect(() => {
    if (!playing) return;
    let frame = 0;
    const step = () => {
      const v = video.current;
      if (!v) return;
      setPosition(v.currentTime);
      if (v.currentTime >= range.end) {
        v.pause();
        setPlaying(false);
        return;
      }
      frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [playing, range.end]);

  const seek = (t: number) => {
    setPosition(t);
    if (video.current) video.current.currentTime = t;
  };

  const key = exportKey(format, range, gifFPS, gifScale);
  const kept = range.end - range.start;
  const gif = gifSize(probe.width, probe.height, gifScale);
  const gifBytes = estimateGif(gif.width, gif.height, gifTimes(range.start, range.end, gifFPS).length);
  const current = made.current.get(format);
  const size =
    current?.key === key
      ? bytesText(t, current.file.size)
      : format === "gif"
        ? t("sizeApprox", { size: bytesText(t, gifBytes) })
        : t("sizeApprox", { size: bytesText(t, estimateVideo(file.size, kept, probe.duration)) });

  const run = (): ExportJob => {
    const onProgress = (done: number) => setProgress(done);
    if (format === "gif") return exportGif(file, id, range, gifFPS, gifScale, onProgress);
    return exportVideo(file, id, format, range, codecs[format]!, probe, onProgress);
  };

  const actions: EditorActions = {
    rename: setName,
    commitName: () => {
      const next = name.trim() || undefined;
      if (next === storedName.current) return;
      storedName.current = next;
      void updateMeta(id, { name: next });
    },
    setRange: (r) => {
      setRange(r);
      setSaved(null);
    },
    seek,
    togglePlay: () => {
      const v = video.current;
      if (!v) return;
      if (!v.paused) {
        v.pause();
        setPlaying(false);
        return;
      }
      if (v.currentTime < range.start || v.currentTime >= range.end - 0.05) v.currentTime = range.start;
      void v.play().then(
        () => setPlaying(true),
        (e) => setError(t("errorPreview", { detail: describe(e) })),
      );
    },
    setFormat: (f) => {
      setFormat(f);
      setSaved(null);
    },
    setGifFPS: (v) => {
      setGifFPS(v);
      setSaved(null);
    },
    setGifScale: (v) => {
      setGifScale(v);
      setSaved(null);
    },
    save: async (saveAs) => {
      if (job.current) return;
      setError(null);
      setSaved(null);
      video.current?.pause();
      setPlaying(false);
      const cached = made.current.get(format);
      let out = cached?.key === key ? cached : null;
      if (!out) {
        setProgress(0);
        const j = run();
        job.current = j;
        try {
          out = { key, name: j.name, file: await j.done };
          made.current.set(format, out);
          if (cached) {
            retired.current.add(cached.name);
            sweep();
          }
        } catch (e) {
          if (!(e instanceof Cancelled)) setError(failure("errorExport", e));
          return;
        } finally {
          job.current = null;
          setProgress(null);
        }
      }
      const url = URL.createObjectURL(out.file);
      try {
        const downloadId = await chrome.downloads.download({ url, filename: `${FOLDER}/${fileName(name, at, EXTENSIONS[format])}`, conflictAction: "uniquify", saveAs });
        downloading.current.set(downloadId, { url, name: out.name });
        await settle(downloadId);
      } catch (e) {
        URL.revokeObjectURL(url);
        setError(failure("errorSave", e));
      }
    },
    cancel: () => job.current?.cancel(),
    showInFolder: () => {
      if (lastSaved.current !== null) chrome.downloads.show(lastSaved.current);
    },
  };

  return (
    <Editor
      t={t}
      name={name}
      defaultName={defaultName}
      probe={probe}
      src={src}
      videoRef={video}
      range={range}
      position={position}
      playing={playing}
      format={format}
      gifFPS={gifFPS}
      gifScale={gifScale}
      codecs={format === "gif" ? undefined : codecs[format]}
      size={size}
      gifLarge={format === "gif" && gifBytes > GIF_WARN_BYTES ? t("sizeApprox", { size: bytesText(t, gifBytes) }) : null}
      progress={progress}
      saved={saved}
      error={error}
      actions={actions}
      onVideoTime={() => !playing && video.current && setPosition(video.current.currentTime)}
      onVideoError={() => setError(t("errorPreview", { detail: video.current?.error?.message || "error" }))}
    />
  );
}

function Message({ t, text }: { t: Translate; text: string }) {
  return (
    <main className="mx-auto flex max-w-md flex-col gap-4 px-6 py-16">
      <header className="flex items-center gap-2.5">
        <img src="/icons/icon-48.png" alt="" width={28} height={28} />
        <h1 className="text-[17px] font-semibold tracking-tight text-ink">{t("appName")}</h1>
      </header>
      <p className="text-[14px] text-text2" role="alert" data-testid="message">
        {text}
      </p>
    </main>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>{"missing" in loaded ? <Message t={t} text={t("editorMissing")} /> : "error" in loaded ? <Message t={t} text={loaded.error} /> : <App {...loaded} />}</StrictMode>,
);
